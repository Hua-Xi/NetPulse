package org.netpulse.mobile

import android.content.Context
import android.os.Build
import android.os.Handler
import android.os.Looper
import org.json.JSONObject
import java.io.File
import java.net.HttpURLConnection
import java.net.Proxy
import java.net.URL
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import kotlin.concurrent.thread

internal data class Connection(val port: Int, val token: String) {
    val origin get() = "http://127.0.0.1:$port"
    fun json(): String = JSONObject().put("port", port).put("token", token).toString()
}

internal class CoreSession(private val context: Context) {
    private val main = Handler(Looper.getMainLooper())
    private val networkWorker = Executors.newSingleThreadExecutor()
    private val guard = Object()
    @Volatile private var closed = false
    @Volatile var connection: Connection? = null
        private set
    private var child: Process? = null
    private var aiTunnel: AiNetworkTunnel? = null

    fun start(onReady: () -> Unit, onError: (String) -> Unit) {
        thread(name = "netpulse-core") {
            try {
                val exe = File(context.applicationInfo.nativeLibraryDir, "libnetpulse_core.so")
                val process = synchronized(guard) {
                    if (closed) return@thread
                    ProcessBuilder(exe.absolutePath, "-data-dir", context.filesDir.absolutePath, "-watch-stdin")
                        .directory(context.filesDir).apply {
                            environment()["SSL_CERT_DIR"] = "/apex/com.android.conscrypt/cacerts:/system/etc/security/cacerts"
                            runCatching { AiNetworkTunnel(context) }.getOrNull()?.also { tunnel ->
                                aiTunnel = tunnel
                                environment()["NETPULSE_AI_ROUTE"] = tunnel.address
                                environment()["NETPULSE_AI_ROUTE_TOKEN"] = tunnel.token
                            }
                            environment()["NETPULSE_DEVICE_MODEL"] = Build.MODEL.orEmpty().trim().ifEmpty { "android" }
                            environment()["TMPDIR"] = context.cacheDir.absolutePath
                        }.start().also { child = it }
                }
                thread(name = "netpulse-stderr", isDaemon = true) {
                    runCatching { process.errorStream.use { val buffer = ByteArray(2048); while (it.read(buffer) >= 0) { } } }
                }
                val timeout = Runnable { if (connection == null) terminate(process) }
                main.postDelayed(timeout, 15000)
                try {
                    val reader = process.inputStream.bufferedReader(Charsets.UTF_8)
                    val line = StringBuilder()
                    while (line.length < 512) {
                        val c = reader.read()
                        check(c >= 0) { "核心启动后未返回连接信息" }
                        if (c == 10) break
                        line.append(c.toChar())
                    }
                    val handshake = JSONObject(line.toString())
                    val port = handshake.getInt("port")
                    val token = handshake.getString("token")
                    check(port in 1..65535 && token.matches(Regex("[0-9a-fA-F]{48}|[A-Za-z0-9_/+\\-]{32}"))) { "核心连接信息无效" }
                    synchronized(guard) {
                        if (closed) return@thread
                        connection = Connection(port, token)
                    }
                    main.post { if (!closed) onReady() }
                    process.waitFor()
                    if (!closed) throw IllegalStateException("诊断核心已退出")
                } finally { main.removeCallbacks(timeout) }
            } catch (ex: Exception) {
                if (!closed) main.post { if (!closed) onError(ex.localizedMessage ?: "无法启动诊断核心") }
            } finally {
                connection = null
                synchronized(guard) { child?.let(::terminate); child = null; aiTunnel?.close(); aiTunnel = null }
            }
        }
    }

    fun publishNetwork(json: String, published: () -> Unit = {}) = postLocal("native-network", json, published)

    fun readActivities(result: (Set<String>?) -> Unit) {
        val c = connection
        if (closed || c == null) { result(null); return }
        runCatching { networkWorker.execute {
            val http = URL(c.origin + "/api/activities").openConnection(Proxy.NO_PROXY) as HttpURLConnection
            val active = try {
                http.connectTimeout = 1000
                http.readTimeout = 1500
                http.instanceFollowRedirects = false
                http.setRequestProperty("X-NetPulse-Token", c.token)
                require(http.responseCode == 200)
                val json = JSONObject(http.inputStream.bufferedReader().use { it.readText() })
                json.keys().asSequence().filter { json.optBoolean(it) }.toSet()
            } catch (_: Exception) { null } finally { http.disconnect() }
            main.post { result(active) }
        } }.onFailure { result(null) }
    }

    private fun postLocal(route: String, json: String, published: () -> Unit) {
        val c = connection ?: return
        if (closed) return
        runCatching { networkWorker.execute {
            if (closed) return@execute
            val url = URL(c.origin + "/api/" + route)
            val http = url.openConnection(Proxy.NO_PROXY) as HttpURLConnection
            try {
                http.connectTimeout = 1000
                http.readTimeout = 1500
                http.instanceFollowRedirects = false
                http.requestMethod = "POST"
                http.setRequestProperty("Origin", c.origin)
                http.setRequestProperty("Referer", c.origin + "/app/index.html")
                http.setRequestProperty("X-NetPulse-Token", c.token)
                http.setRequestProperty("Content-Type", "application/json")
                http.doOutput = true
                http.outputStream.use { it.write(json.toByteArray(Charsets.UTF_8)) }
                http.responseCode
            } catch (_: java.io.IOException) { /* Network changes can coincide with Activity teardown. */ }
            finally { http.disconnect(); main.post { if (!closed) published() } }
        } }
    }

    private fun terminate(process: Process) {
        runCatching { process.outputStream.close() }
        process.destroy()
        if (Build.VERSION.SDK_INT >= 26) {
            if (!process.waitFor(350, TimeUnit.MILLISECONDS)) process.destroyForcibly()
        }
    }

    fun close() {
        synchronized(guard) {
            closed = true
            connection = null
            aiTunnel?.close()
            aiTunnel = null
            child?.let { process ->
                runCatching { process.outputStream.close() }
                // Let in-flight power recovery finish without blocking the UI during Activity teardown.
                Handler(Looper.getMainLooper()).postDelayed({
                    if (runCatching { process.exitValue() }.isFailure) terminate(process)
                }, 18000)
            }
        }
        networkWorker.shutdownNow()
    }
}
