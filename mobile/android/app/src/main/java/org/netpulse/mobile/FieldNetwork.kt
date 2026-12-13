package org.netpulse.mobile

import android.Manifest
import android.app.Activity
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageManager
import android.location.LocationManager
import android.net.ConnectivityManager
import android.net.LinkProperties
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkInfo
import android.net.NetworkRequest
import android.net.wifi.WifiManager
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.provider.Settings
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.net.Inet4Address
import java.net.Inet6Address
import java.net.InetAddress
import java.net.NetworkInterface

@Suppress("DEPRECATION")
internal class FieldNetwork(private val activity: Activity, private val updated: () -> Unit,
                            private val networkChanged: (String) -> Unit) {
    private companion object { const val DISCOVERY_LEASE_MS = 15_000L }

    private val wifi = activity.applicationContext.getSystemService(WifiManager::class.java)
    private val cm = activity.getSystemService(ConnectivityManager::class.java)
    private val location = activity.getSystemService(LocationManager::class.java)
    private val handler = Handler(Looper.getMainLooper())
    @Volatile private var running = false
    private var asked = false
    @Volatile private var message = "可读取系统缓存，点扫描可刷新"
    private var multicast: WifiManager.MulticastLock? = null
    private var discoveryUntil = 0L
    private var dropUntil = 0L
    private val unlock = Runnable { synchronized(this) { updateMulticast() } }
    private fun releaseMulticast() {
        multicast?.let { if (it.isHeld) it.release() }
        multicast = null
    }

    private val receiver = object : BroadcastReceiver() {
        override fun onReceive(ctx: Context, intent: Intent) {
            message = if (intent.getBooleanExtra(WifiManager.EXTRA_RESULTS_UPDATED, false)) "扫描完成" else "系统返回上次扫描结果"
            updated()
        }
    }
    // A suspended cellular bearer may keep its old address, gateway and DNS.
    // Local Wi-Fi and Ethernet must work even without internet validation.
    private fun cellularPaused(n: Network, caps: NetworkCapabilities?): Boolean {
        if (Build.VERSION.SDK_INT >= 28 && caps != null)
            return !caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_SUSPENDED)
        return cm.getNetworkInfo(n)?.state == NetworkInfo.State.SUSPENDED
    }

    // Android 6–8 may report onLost before allNetworks settles. Keep a small
    // foreground-only watch of network identities, default and mobile suspension.
    private var legacyWatch: LegacyNetworkWatch<Network>? = null
    private var lastLinks: String? = null
    private val legacyCheck = object : Runnable {
        override fun run() {
            if (!running) return
            val watch = legacyWatch ?: return
            if (watch.changed(cm.activeNetwork, cm.allNetworks.toSet()) { cellularPaused(it, null) }) {
                publishNow()
            } else handler.postDelayed(this, 4_000L)
        }
    }
    private fun publishNow() {
        if (!running) return
        val active = cm.activeNetwork
        val watched = if (Build.VERSION.SDK_INT < 28) mutableMapOf<Network, Boolean?>() else null
        val data = links(active, watched)
        legacyWatch = watched?.let { LegacyNetworkWatch(active, it) }
        handler.removeCallbacks(legacyCheck)
        if (watched != null) handler.postDelayed(legacyCheck, 4_000L)
        if (lastLinks != data) {
            lastLinks = data
            networkChanged(data)
        }
    }
    private val publish = Runnable { publishNow() }
    private val settle = Runnable { publishNow() }
    private fun networkTransition() {
        if (!running) return
        handler.post(publish)
        handler.removeCallbacks(settle)
        handler.postDelayed(settle, 1_000L)
    }
    private val callback = object : ConnectivityManager.NetworkCallback() {
        override fun onAvailable(network: Network) = networkTransition()
        override fun onLost(network: Network) = networkTransition()
        override fun onCapabilitiesChanged(network: Network, caps: NetworkCapabilities) {
            if (Build.VERSION.SDK_INT >= 28 && caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR))
                handler.post(publish)
        }
        override fun onLinkPropertiesChanged(network: Network, lp: LinkProperties) { handler.post(publish) }
    }

    fun resume() {
        if (running) return
        running = true
        val filter = IntentFilter(WifiManager.SCAN_RESULTS_AVAILABLE_ACTION)
        if (Build.VERSION.SDK_INT >= 33) activity.registerReceiver(receiver, filter, Context.RECEIVER_NOT_EXPORTED)
        else activity.registerReceiver(receiver, filter)
        // A camera Wi-Fi or USB Ethernet link can coexist with the default mobile network.
        val request = NetworkRequest.Builder().apply {
            if (Build.VERSION.SDK_INT >= 30) {
                clearCapabilities()
            } else {
                removeCapability(NetworkCapabilities.NET_CAPABILITY_NOT_RESTRICTED)
                removeCapability(NetworkCapabilities.NET_CAPABILITY_TRUSTED)
                removeCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)
            }
        }.build()
        cm.registerNetworkCallback(request, callback)
        publishNow()
        updated()
    }

    fun pause() {
        if (!running) return
        running = false
        activity.unregisterReceiver(receiver)
        cm.unregisterNetworkCallback(callback)
        handler.removeCallbacks(publish)
        handler.removeCallbacks(settle)
        handler.removeCallbacks(legacyCheck)
        legacyWatch = null
        lastLinks = null
        synchronized(this) {
            discoveryUntil = 0L
            dropUntil = 0L
            updateMulticast()
        }
    }

    @Synchronized fun enableDiscovery() {
        if (!running) return
        discoveryUntil = SystemClock.uptimeMillis() + DISCOVERY_LEASE_MS
        updateMulticast()
    }

    // The page renews this lease while the core reports active reception.
    // The foreground service owns its own lock when the activity is paused.
    @Synchronized fun setDropDiscovery(active: Boolean) {
        dropUntil = if (active && running) SystemClock.uptimeMillis() + DISCOVERY_LEASE_MS else 0
        updateMulticast()
    }

    private fun updateMulticast() {
        handler.removeCallbacks(unlock)
        val until = maxOf(discoveryUntil, dropUntil)
        if (!running || until <= SystemClock.uptimeMillis() || wifi == null || !wifi.isWifiEnabled) {
            releaseMulticast()
            return
        }
        if (multicast?.isHeld != true) multicast = runCatching {
            wifi.createMulticastLock("NetPulse-discovery").apply {
                setReferenceCounted(false)
                acquire()
            }
        }.getOrNull()
        handler.postAtTime(unlock, until)
    }

    fun links(): String = links(cm.activeNetwork, null)

    private fun links(active: Network?, watched: MutableMap<Network, Boolean?>?): String {
        val rows = JSONArray()
        var mobilePaused = false
        val dns = linkedSetOf<String>()
        for (network in cm.allNetworks.sortedByDescending { it == active }) {
            watched?.put(network, null)
            val caps = cm.getNetworkCapabilities(network)
            if (caps?.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) == true &&
                !caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN)) {
                val paused = cellularPaused(network, caps)
                watched?.put(network, paused)
                if (paused) {
                    mobilePaused = true
                    continue
                }
            }
            val lp = cm.getLinkProperties(network) ?: continue
            val name = lp.interfaceName ?: continue
            // The child process can lack permission to enumerate kernel interfaces
            // via netlink. Resolve the index through Android for multicast membership.
            val index = runCatching {
                if (Build.VERSION.SDK_INT >= 26) android.system.Os.if_nametoindex(name)
                else NetworkInterface.getByName(name)?.index ?: 0
            }.getOrDefault(0)
            val servers = lp.dnsServers.map { addressOnLink(it, name) }
            dns.addAll(servers)
            val transport = when {
                caps?.hasTransport(NetworkCapabilities.TRANSPORT_VPN) == true -> "vpn"
                caps?.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET) == true -> "ethernet"
                caps?.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) == true -> "wifi"
                caps?.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) == true -> "cellular"
                else -> ""
            }
            val speed = when {
                transport == "wifi" && network == active -> runCatching { wifi?.connectionInfo?.linkSpeed }.getOrNull()
                transport == "ethernet" && Regex("[A-Za-z0-9_.-]{1,32}").matches(name) && name != "." && name != ".." ->
                    runCatching { File("/sys/class/net/$name/speed").readText().trim().toIntOrNull() }.getOrNull()
                else -> null
            }
            // Keep IPv4 first on dual-stack interfaces for IPv4-only CCTV discovery.
            val addresses = lp.linkAddresses.sortedBy { if (it.address is Inet4Address) 0 else 1 }
            // LinkProperties scopes DHCP server information to this exact Network.
            // Older Wi-Fi APIs report a global lease; only associate it with the
            // active Wi-Fi and a matching, currently assigned IPv4 address.
            val lpServer = if (Build.VERSION.SDK_INT >= 30) lp.dhcpServerAddress?.takeUnless { it.isAnyLocalAddress || it.isMulticastAddress }?.hostAddress else null
            val lease = if (network == active && transport == "wifi") runCatching {
                val info = wifi?.dhcpInfo
                if (info == null || info.ipAddress == 0 || info.serverAddress == 0 ||
                    info.leaseDuration <= 0 || wifi?.connectionInfo?.ipAddress != info.ipAddress) null else info
            }.getOrNull() else null
            for (link in addresses) {
                val address = link.address
                if (address.isLoopbackAddress || address.isAnyLocalAddress) continue
                // On dual-stack links the link-local address adds no usable target to the picker.
                if (address is Inet6Address && address.isLinkLocalAddress &&
                    addresses.any { !it.address.isLinkLocalAddress }) continue
                val gateway = lp.routes.firstOrNull {
                    val hop = it.gateway
                    it.isDefaultRoute && hop != null && !hop.isAnyLocalAddress &&
                        ((hop is Inet4Address) == (address is Inet4Address))
                }?.gateway
                val row = JSONObject().put("name", name).put("index", index.coerceAtLeast(0)).put("ip", addressOnLink(address, name))
                    .put("prefix", link.prefixLength).put("gateway", gateway?.let { addressOnLink(it, name) } ?: "")
                    .put("transport", transport).put("networkId", network.networkHandle.toString())
                    .put("default", network == active)
                    .put("dns", JSONArray(servers))
                    .put("routes", JSONArray(lp.routes.map { it.destination }.filter { it.address is Inet4Address && it.prefixLength > 0 }.take(128).map { it.toString() }))
                if (speed != null && speed in 1..1_000_000) row.put("speedMbps", speed)
                if (address is Inet4Address) {
                    if (lpServer != null) row.put("dhcpServer", lpServer)
                    if (lease != null && wifiIPv4(lease.ipAddress) == address.hostAddress) {
                        val server = wifiIPv4(lease.serverAddress)
                        if (lpServer == null || lpServer == server) {
                            row.put("dhcpServer", server).put("leaseIP", address.hostAddress)
                        }
                    }
                }
                rows.put(row)
            }
        }
        return JSONObject().put("interfaces", rows).put("dns", JSONArray(dns.toList()))
            .put("mobilePaused", mobilePaused && rows.length() == 0).toString()
    }

    private fun wifiIPv4(value: Int) = (0..3).joinToString(".") { ((value ushr (8 * it)) and 255).toString() }

    private fun addressOnLink(address: InetAddress, name: String): String {
        val host = address.hostAddress.orEmpty().substringBefore('%')
        return if (address is Inet6Address && address.isLinkLocalAddress) "$host%$name" else host
    }

    private fun granted(p: String) = activity.checkSelfPermission(p) == PackageManager.PERMISSION_GRANTED
    private fun located() = if (Build.VERSION.SDK_INT >= 28) location.isLocationEnabled
        else Settings.Secure.getInt(activity.contentResolver, Settings.Secure.LOCATION_MODE, 0) != 0

    fun requestPermission() {
        if (asked && !granted(Manifest.permission.ACCESS_FINE_LOCATION) &&
            !activity.shouldShowRequestPermissionRationale(Manifest.permission.ACCESS_FINE_LOCATION)) {
            activity.startActivity(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS,
                android.net.Uri.parse("package:" + activity.packageName)))
            return
        }
        val permissions = mutableListOf(Manifest.permission.ACCESS_COARSE_LOCATION, Manifest.permission.ACCESS_FINE_LOCATION)
        if (Build.VERSION.SDK_INT >= 33) permissions.add(Manifest.permission.NEARBY_WIFI_DEVICES)
        if (permissions.any { !granted(it) }) {
            asked = true
            activity.requestPermissions(permissions.toTypedArray(), 42)
        } else updated()
    }

    fun scan() {
        message = when {
            wifi == null || !wifi.isWifiEnabled -> "请先开启 Wi-Fi"
            !granted(Manifest.permission.ACCESS_FINE_LOCATION) -> "请授予精确位置权限"
            !located() -> "请开启系统定位后扫描"
            runCatching { wifi.startScan() }.getOrDefault(false) -> "正在扫描，等待系统返回"
            else -> "系统暂缓扫描，显示最近结果"
        }
        updated()
    }

    fun snapshot(): String {
        val allowed = granted(Manifest.permission.ACCESS_FINE_LOCATION)
        val enabled = wifi?.isWifiEnabled == true
        val results = JSONArray()
        var current: Any = JSONObject.NULL
        var timestamp = 0L
        val locationOn = located()
        var status = message
        if (enabled && allowed && locationOn) {
            try {
                wifi.connectionInfo?.let { info ->
                    if (info.networkId >= 0) current = JSONObject().put("ssid", info.ssid?.trim('"') ?: "")
                        .put("bssid", info.bssid ?: "").put("rssi", info.rssi).put("frequency", info.frequency)
                }
                for (ap in wifi.scanResults.sortedByDescending { it.level }.take(512)) {
                    results.put(JSONObject().put("ssid", ap.SSID ?: "").put("bssid", ap.BSSID ?: "")
                        .put("rssi", ap.level).put("frequency", ap.frequency))
                    timestamp = maxOf(timestamp, ap.timestamp / 1000L)
                }
            } catch (_: SecurityException) { status = "系统限制了扫描结果，请检查位置权限" }
        } else status = when {
            !enabled -> "Wi-Fi 未开启"
            !allowed -> "扫描需要精确位置权限"
            else -> "请开启系统定位"
        }
        if (timestamp > 0) timestamp = System.currentTimeMillis() - (SystemClock.elapsedRealtime() - timestamp).coerceAtLeast(0)
        return JSONObject().put("enabled", enabled).put("permission", allowed).put("locationEnabled", locationOn)
            .put("status", status).put("current", current).put("results", results).put("timestamp", timestamp).toString()
    }
}

// Hold a cellular request for the duration of one AI connection if Android has put mobile data to sleep.
internal fun <T> withInternetNetwork(context: Context, use: (Network?) -> T): T {
    val manager = context.getSystemService(ConnectivityManager::class.java) ?: return use(null)
    fun validated(network: Network): Boolean {
        val caps = manager.getNetworkCapabilities(network) ?: return false
        return caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) &&
            caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED)
    }
    val active = manager.activeNetwork
    if (active != null) {
        if (validated(active)) return use(active)
        if (manager.getNetworkCapabilities(active)?.hasTransport(NetworkCapabilities.TRANSPORT_VPN) == true) {
            return use(null)
        }
    }
    manager.allNetworks.firstOrNull(::validated)?.let { return use(it) }
    val available = java.util.concurrent.CountDownLatch(1)
    val chosen = java.util.concurrent.atomic.AtomicReference<Network>()
    val callback = object : ConnectivityManager.NetworkCallback() {
        override fun onCapabilitiesChanged(network: Network, capabilities: NetworkCapabilities) {
            if (capabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED)) {
                chosen.set(network)
                available.countDown()
            }
        }
        override fun onUnavailable() { available.countDown() }
    }
    val request = NetworkRequest.Builder()
        .addTransportType(NetworkCapabilities.TRANSPORT_CELLULAR)
        .addCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET).build()
    try {
        manager.requestNetwork(request, callback)
    } catch (_: SecurityException) { return use(null) }
      catch (_: RuntimeException) { return use(null) }
    return try {
        available.await(2500, java.util.concurrent.TimeUnit.MILLISECONDS)
        use(chosen.get()?.takeIf(::validated))
    } finally {
        runCatching { manager.unregisterNetworkCallback(callback) }
    }
}
