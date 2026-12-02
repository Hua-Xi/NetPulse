package org.netpulse.mobile

import android.content.Context
import java.io.InputStream
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.ServerSocket
import java.net.Socket
import java.security.MessageDigest
import java.security.SecureRandom
import java.util.Collections
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.Executors
import java.util.concurrent.Semaphore
import kotlin.concurrent.thread

// Only the Go child receives the address and secret. TLS remains end-to-end in Go.
internal class AiNetworkTunnel(private val context: Context) : AutoCloseable {
    private val server = ServerSocket(0, 4, InetAddress.getByName("127.0.0.1"))
    private val workers = Executors.newFixedThreadPool(2)
    private val slots = Semaphore(2)
    private val open = Collections.newSetFromMap(ConcurrentHashMap<Socket, Boolean>())
    val address = "127.0.0.1:${server.localPort}"
    val token = ByteArray(24).also { SecureRandom().nextBytes(it) }.joinToString("") { "%02x".format(it) }

    init {
        thread(name = "netpulse-ai-accept", isDaemon = true) {
            while (!server.isClosed) {
                val client = runCatching { server.accept() }.getOrNull() ?: break
                if (!slots.tryAcquire()) {
                    client.close()
                    continue
                }
                open.add(client)
                try {
                    workers.execute {
                        try { client.use { serve(it) } }
                        catch (_: java.io.IOException) { /* The core owns request timeouts. */ }
                        catch (_: InterruptedException) { Thread.currentThread().interrupt() }
                        finally { open.remove(client); slots.release() }
                    }
                } catch (_: java.util.concurrent.RejectedExecutionException) {
                    open.remove(client)
                    client.close()
                    slots.release()
                }
            }
        }
    }

    private fun line(input: InputStream): String {
        val value = StringBuilder()
        while (value.length < 1024) {
            val octet = input.read()
            if (octet == 10) return value.toString().removeSuffix("\r")
            if (octet < 0 || octet > 127) break
            value.append(octet.toChar())
        }
        throw java.io.IOException("Invalid local tunnel header")
    }

    private fun serve(client: Socket) {
        client.soTimeout = 2000
        val input = client.getInputStream().buffered()
        val output = client.getOutputStream()
        val parts = line(input).split(' ')
        if (parts.size != 3 || parts[0] != "CONNECT" || parts[2] != "HTTP/1.1") return
        val address = parts[1]
        val host = address.substringBeforeLast(':').removeSurrounding("[", "]")
        val port = address.substringAfterLast(':').toIntOrNull() ?: return
        if (port !in 1..65535 || host.length !in 1..253 || !host.matches(Regex("[A-Za-z0-9._:\\-]+"))) return
        var secret = ""
        var complete = false
        for (i in 0 until 12) {
            val header = line(input)
            if (header.isEmpty()) { complete = true; break }
            if (header.substringBefore(':').equals("X-NetPulse-Route-Token", true)) {
                secret = header.substringAfter(':').trim()
            }
        }
        if (!complete || !MessageDigest.isEqual(secret.toByteArray(), token.toByteArray())) return
        fun reply(status: String) {
            output.write("HTTP/1.1 $status\r\n\r\n".toByteArray(Charsets.US_ASCII))
            output.flush()
        }
        withInternetNetwork(context) { network ->
            if (network == null) {
                reply("503 No validated network")
                return@withInternetNetwork
            }
            var remote: Socket? = null
            for (ip in network.getAllByName(host).take(3)) {
                val candidate = network.socketFactory.createSocket()
                try {
                    candidate.connect(InetSocketAddress(ip, port), 1800)
                    remote = candidate
                    break
                } catch (_: java.io.IOException) { candidate.close() }
            }
            val upstream = remote ?: run {
                reply("502 Cannot reach AI endpoint")
                return@withInternetNetwork
            }
            upstream.use {
                client.soTimeout = 40000
                upstream.soTimeout = 40000
                reply("200 Connection Established")
                val upload = thread(name = "netpulse-ai-upload", isDaemon = true) {
                    runCatching { input.copyTo(upstream.getOutputStream()) }
                    runCatching { upstream.close() }
                }
                try {
                    upstream.getInputStream().copyTo(output)
                } finally {
                    runCatching { upstream.close() }
                    runCatching { client.close() }
                    upload.join(1000)
                }
            }
        }
    }

    override fun close() {
        runCatching { server.close() }
        open.forEach { runCatching { it.close() } }
        workers.shutdownNow()
    }
}
