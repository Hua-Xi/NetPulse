package org.netpulse.mobile

import com.google.zxing.BinaryBitmap
import com.google.zxing.DecodeHintType
import com.google.zxing.RGBLuminanceSource
import com.google.zxing.common.HybridBinarizer
import com.google.zxing.qrcode.QRCodeReader
import java.net.Inet6Address
import java.net.InetAddress
import java.net.URI
import java.net.URLDecoder

internal data class PairingAddress(val url: String, val pin: String)

internal object RemotePairing {
    private val invalid = "请填写电脑上显示的 HTTP 或 HTTPS 局域网地址"

    private fun lan(host: String): Boolean {
        val value = host.removePrefix("[").removeSuffix("]")
        if (value.contains(':')) {
            if (!Regex("[0-9a-fA-F:]+").matches(value)) return false
            val address = runCatching { InetAddress.getByName(value) }.getOrNull() as? Inet6Address ?: return false
            return (address.address[0].toInt() and 254) == 252 || address.isLinkLocalAddress
        }
        val parts = value.split('.')
        if (parts.size != 4) return false
        val v = parts.map { p ->
            if (!Regex("0|[1-9][0-9]{0,2}").matches(p)) return false
            p.toInt().takeIf { it in 0..255 } ?: return false
        }
        return v[0] == 10 || v[0] == 172 && v[1] in 16..31 ||
            v[0] == 192 && v[1] == 168 || v[0] == 169 && v[1] == 254
    }

    fun readQR(width: Int, height: Int, pixels: IntArray): String {
        require(width > 0 && height > 0 && width.toLong() * height == pixels.size.toLong()) { invalid }
        val source = RGBLuminanceSource(width, height, pixels)
        val hints = mapOf(DecodeHintType.TRY_HARDER to true)
        val reader = QRCodeReader()
        val text = reader.decode(BinaryBitmap(HybridBinarizer(source)), hints).text
        return text
    }

    fun scan(width: Int, height: Int, pixels: IntArray) = parse(readQR(width, height, pixels))

    fun parse(raw: String, typedPin: String = ""): PairingAddress {
        require(raw.length <= 2048) { invalid }
        val lines = raw.trim().lines().map { it.trim() }.filter { it.isNotEmpty() }
        require(lines.size in 1..2) { invalid }
        val url = lines.first()
        val u = runCatching { URI(url) }.getOrNull() ?: throw IllegalArgumentException(invalid)
        require((u.scheme == "http" || u.scheme == "https") && u.rawUserInfo == null &&
            u.host?.let(::lan) == true && (u.port == -1 || u.port in 1..65535) &&
            !u.rawPath.orEmpty().startsWith("//")) { invalid }
        val pins = mutableListOf<String>()
        if (typedPin.isNotBlank()) pins += typedPin.trim()
        if (lines.size == 2) {
            val m = Regex("(?:PIN\\s*[：:=]?\\s*)?([0-9]{6})", RegexOption.IGNORE_CASE).matchEntire(lines[1])
            require(m != null) { "无法识别配对码，请手动输入六位 PIN" }
            pins += m.groupValues[1]
        }
        // Keep the desktop route and all other parameters byte-for-byte.
        val query = u.rawQuery?.split('&')?.filter { item ->
            val name = URLDecoder.decode(item.substringBefore('='), "UTF-8")
            if (!name.equals("pin", true)) return@filter true
            pins += URLDecoder.decode(item.substringAfter('=', ""), "UTF-8")
            false
        }?.joinToString("&").orEmpty()
        require(pins.all { Regex("[0-9]{6}").matches(it) } && pins.distinct().size <= 1) {
            "请核对六位 PIN，二维码与输入框的 PIN 需一致"
        }
        require(!Regex("(?:^|[?&])pin=", RegexOption.IGNORE_CASE).containsMatchIn(u.rawFragment.orEmpty())) {
            "请将地址中的 PIN 单独输入"
        }
        val base = url.substringBefore('#').substringBefore('?')
        val address = base + (if (query.isEmpty()) "" else "?$query") + (u.rawFragment?.let { "#$it" } ?: "")
        return PairingAddress(address, pins.firstOrNull().orEmpty())
    }
}
