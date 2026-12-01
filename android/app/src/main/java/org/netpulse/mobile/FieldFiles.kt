package org.netpulse.mobile

import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Matrix
import androidx.exifinterface.media.ExifInterface
import java.io.File
import java.io.InputStream
import java.nio.ByteBuffer
import java.nio.charset.CharacterCodingException
import java.nio.charset.Charset

internal object FieldFiles {
    const val photoInputLimit = 32 * 1024 * 1024
    const val resultLimit = 4 * 1024 * 1024

    fun copy(input: InputStream, file: File, limit: Int) {
        file.outputStream().use { dst ->
            val buffer = ByteArray(32768)
            var total = 0
            while (true) {
                val n = input.read(buffer)
                if (n < 0) break
                total += n
                require(total <= limit) { "文件超过 ${limit / 1024 / 1024} MiB" }
                check(!Thread.currentThread().isInterrupted) { "读取已取消" }
                dst.write(buffer, 0, n)
            }
            require(total > 0) { "所选文件为空" }
        }
    }

    fun sample(width: Int, height: Int): Int {
        require(width in 1..65535 && height in 1..65535) { "图片格式或尺寸无效" }
        var factor = 1
        while ((maxOf(width, height) + factor - 1) / factor > 2048) factor *= 2
        return factor
    }

    fun jpeg(source: File, dest: File) {
        require(source.length() in 1L..photoInputLimit.toLong()) { "照片为空或超过 32 MiB" }
        val options = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        BitmapFactory.decodeFile(source.path, options)
        options.inSampleSize = sample(options.outWidth, options.outHeight)
        options.inJustDecodeBounds = false
        val exif = runCatching { ExifInterface(source.path) }.getOrNull()
        val bitmap = requireNotNull(BitmapFactory.decodeFile(source.path, options)) { "系统无法解码这张照片" }
        try {
            val matrix = Matrix()
            // ExifInterface.rotationDegrees is defined after the horizontal flip.
            if (exif?.isFlipped == true) matrix.postScale(-1f, 1f)
            matrix.postRotate((exif?.rotationDegrees ?: 0).toFloat())
            val oriented = if (matrix.isIdentity) bitmap else Bitmap.createBitmap(bitmap, 0, 0,
                bitmap.width, bitmap.height, matrix, true)
            try {
                for (quality in listOf(88, 74, 58)) {
                    dest.outputStream().use { check(oriented.compress(Bitmap.CompressFormat.JPEG, quality, it)) { "照片编码失败" } }
                    if (dest.length() <= resultLimit) return
                }
                throw IllegalArgumentException("压缩后的照片仍超过 4 MiB")
            } finally { if (oriented !== bitmap) oriented.recycle() }
        } finally { bitmap.recycle() }
    }

    fun dxf(source: File, dest: File) {
        require(source.length() in 1L..resultLimit.toLong()) { "DXF 为空或超过 4 MiB" }
        val bytes = source.readBytes()
        require(bytes.none { it == 0.toByte() }) { "请选择文本格式的 DXF" }
        val text = try {
            Charsets.UTF_8.newDecoder().decode(ByteBuffer.wrap(bytes)).toString().removePrefix("\uFEFF")
        } catch (_: CharacterCodingException) {
            val header = String(bytes, 0, minOf(bytes.size, 65536), Charsets.ISO_8859_1)
            require(Regex("""(?i)[$]DWGCODEPAGE\s+3\s+ANSI_936\b""").containsMatchIn(header)) {
                "DXF 编码无法识别，请另存为 UTF-8 文本 DXF"
            }
            Charset.forName("GBK").newDecoder().decode(ByteBuffer.wrap(bytes)).toString()
        }
        val utf8 = text.toByteArray(Charsets.UTF_8)
        require(utf8.size <= resultLimit) { "DXF 转为 UTF-8 后超过 4 MiB" }
        dest.writeBytes(utf8)
    }
}
