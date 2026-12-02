package org.netpulse.mobile

import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.Proxy
import java.net.URL

// The core owns the write policy and single-use confirmations. Keep its decision and the actual
// USB write in the same native call, bound to the current physical connection.
internal fun guardedUsbWrite(connection: Connection, session: String, line: String, ticket: String,
                            deliver: (ByteArray) -> Unit): JSONObject {
    val bytes = line.toByteArray(Charsets.UTF_8)
    require(bytes.size <= 1024 && line.none { it.isISOControl() }) { "一次只能发送一行，限 1024 字节" }
    require(ticket.length <= 128) { "确认已失效" }
    val payload = JSONObject().put("session", "usb:" + session).put("line", line).put("ticket", ticket)
        .toString().toByteArray(Charsets.UTF_8)
    val http = URL(connection.origin + "/api/switch/guard").openConnection(Proxy.NO_PROXY) as HttpURLConnection
    try {
        http.connectTimeout = 1500
        http.readTimeout = 2000
        http.instanceFollowRedirects = false
        http.requestMethod = "POST"
        http.setRequestProperty("Origin", connection.origin)
        http.setRequestProperty("Referer", connection.origin + "/app/index.html")
        http.setRequestProperty("X-NetPulse-Token", connection.token)
        http.setRequestProperty("Content-Type", "application/json")
        http.doOutput = true
        http.setFixedLengthStreamingMode(payload.size)
        http.outputStream.use { it.write(payload) }
        val status = http.responseCode
        val stream = if (status == 200) http.inputStream else http.errorStream
        val body = checkNotNull(stream) { "命令未通过审核" }.bufferedReader(Charsets.UTF_8).use {
            val result = StringBuilder()
            val buf = CharArray(512)
            while (true) {
                val n = it.read(buf)
                if (n < 0) break
                check(result.length + n <= 2048) { "命令审核响应异常" }
                result.append(buf, 0, n)
            }
            JSONObject(result.toString())
        }
        check(status == 200) { body.optString("error", "命令未通过审核") }
        if (body.optBoolean("confirm")) {
            check(body.optString("ticket").isNotEmpty()) { "命令审核响应缺少确认票据" }
            return body
        }
        check(body.opt("allowed") == true) { "未收到命令许可" }
    } finally { http.disconnect() }
    deliver(bytes + 13.toByte())
    return JSONObject().put("ok", true)
}
