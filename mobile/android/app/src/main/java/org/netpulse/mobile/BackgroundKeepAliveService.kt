package org.netpulse.mobile

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.wifi.WifiManager
import android.os.Build
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat
import androidx.core.content.ContextCompat

/** All lifecycle transitions are serialized on the main looper. The process may
 * outlive its Activity while a native task is running. No tokens are persisted. */
internal object TaskRuntime {
    private val main = Handler(Looper.getMainLooper())
    private var core: CoreSession? = null
    private var context: Context? = null
    private var owner: Any? = null
    private var launched = false
    private var checking = false
    private var ready: (() -> Unit)? = null
    private var failed: ((String) -> Unit)? = null
    private var labels = ""
    private var serviceRequested = false
    private val poll = Runnable { refresh() }
    private val names = mapOf("capture" to "小白抓包", "batch" to "批量长 Ping", "bench" to "会话压测",
        "sink" to "会话接收", "video" to "监控预览", "l3" to "三层扫描", "power" to "上电计时",
        "overnight" to "过夜哨兵", "share" to "文件共享", "watchdiag" to "整网监控诊断", "lanbench" to "内网测速", "lanbench-rx" to "测速接收端", "routeload" to "路由负载测试", "routeload-rx" to "路由负载接收端", "lan" to "测速", "ghost" to "断网记录", "morse" to "闪灯寻线", "drop" to "局域网快传")

    fun describe(keys: Set<String>): String = keys.map { names[it] ?: "诊断任务" }.distinct().sorted().joinToString("、")

    fun attach(app: Context, activity: Any): CoreSession {
        owner = activity
        context = app.applicationContext
        return core ?: CoreSession(app.applicationContext).also { core = it }
    }

    fun start(session: CoreSession, onReady: () -> Unit, onError: (String) -> Unit) {
        ready = onReady
        failed = onError
        if (session.connection != null) { onReady(); refresh(); return }
        if (launched) return
        launched = true
        session.start({
            if (core === session) { ready?.invoke(); refresh() }
        }, { reason ->
            if (core === session) {
                val listener = failed
                release()
                listener?.invoke(reason)
            }
        })
    }

    fun detach(activity: Any) {
        if (owner !== activity) return
        owner = null
        ready = null
        failed = null
        if (serviceRequested) return
        if (core?.connection == null) release() else refresh()
    }

    fun refresh() {
        val session = core ?: return
        if (checking || session.connection == null) return
        val app = context ?: return
        checking = true
        session.readActivities { keys ->
            if (core !== session) return@readActivities
            checking = false
            if (keys != null) {
                val now = describe(keys)
                if (now.isNotEmpty() && (!serviceRequested || now != labels)) {
                    val intent = Intent(app, BackgroundKeepAliveService::class.java).putExtra("tasks", now).putExtra("discovery", "drop" in keys).putExtra("keepAwake", "overnight" in keys || "routeload" in keys || "routeload-rx" in keys)
                    serviceRequested = runCatching { ContextCompat.startForegroundService(app, intent); true }.getOrDefault(false)
                } else if (now.isEmpty() && serviceRequested) stopService(app)
                labels = now
            }
            if (owner == null && !serviceRequested) { release(); return@readActivities }
            main.removeCallbacks(poll)
            if (serviceRequested) main.postDelayed(poll, 2000)
        }
    }

    private fun stopService(app: Context) {
        serviceRequested = false
        app.stopService(Intent(app, BackgroundKeepAliveService::class.java))
    }

    private fun release() {
        main.removeCallbacks(poll)
        if (serviceRequested) context?.let(::stopService)
        val old = core
        core = null
        owner = null
        ready = null
        failed = null
        checking = false
        launched = false
        labels = ""
        context = null
        old?.close()
    }
}

class BackgroundKeepAliveService : Service() {
    private var sentinelLock: android.os.PowerManager.WakeLock? = null
    private fun keepSampling(enabled: Boolean) {
        if (enabled && sentinelLock == null) {
            sentinelLock = getSystemService(android.os.PowerManager::class.java)
                .newWakeLock(android.os.PowerManager.PARTIAL_WAKE_LOCK, "NetPulse:Sampling").apply {
                    setReferenceCounted(false)
                    acquire()
                }
        } else if (!enabled) {
            sentinelLock?.let { if (it.isHeld) it.release() }
            sentinelLock = null
        }
    }
    private var discoveryLock: WifiManager.MulticastLock? = null
    override fun onBind(intent: Intent?): IBinder? = null

    private fun multicast(enabled: Boolean) {
        if (enabled && discoveryLock == null) {
            discoveryLock = runCatching {
                applicationContext.getSystemService(WifiManager::class.java)?.createMulticastLock("NetPulse-quick-transfer")?.apply {
                    setReferenceCounted(false)
                    acquire()
                }
            }.getOrNull()
        } else if (!enabled) {
            discoveryLock?.let { if (it.isHeld) it.release() }
            discoveryLock = null
        }
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val channel = "netpulse-running-tasks"
        val manager = getSystemService(NotificationManager::class.java)
        if (Build.VERSION.SDK_INT >= 26) {
            manager.createNotificationChannel(NotificationChannel(channel, "运行中的现场任务", NotificationManager.IMPORTANCE_LOW))
        }
        val open = Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP)
        val pending = PendingIntent.getActivity(this, 0, open, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        val notification = NotificationCompat.Builder(this, channel).setSmallIcon(android.R.drawable.stat_notify_sync)
            .setContentTitle("网脉正在后台运行").setContentText(intent?.getStringExtra("tasks") ?: "现场任务")
            .setContentIntent(pending).setOnlyAlertOnce(true).setOngoing(true).setCategory(Notification.CATEGORY_SERVICE).build()
        ServiceCompat.startForeground(this, 17920, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC)
        keepSampling(intent?.getBooleanExtra("keepAwake", false) == true)
        multicast(intent?.getBooleanExtra("discovery", false) == true)
        return START_NOT_STICKY
    }

    override fun onDestroy() {
        keepSampling(false)
        multicast(false)
        @Suppress("DEPRECATION")
        stopForeground(true)
        super.onDestroy()
    }
}
