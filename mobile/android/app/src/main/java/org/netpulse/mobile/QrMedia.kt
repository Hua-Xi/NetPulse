package org.netpulse.mobile

import android.Manifest
import android.content.ContentValues
import android.content.pm.PackageManager
import android.graphics.BitmapFactory
import android.media.MediaScannerConnection
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.provider.MediaStore
import android.util.Base64
import org.json.JSONObject
import java.io.File
import java.util.concurrent.Executors

internal class QrMedia(private val activity: MainActivity, private val event: (String, String) -> Unit) {
    companion object {
        const val PermissionCode = 43
        private const val limit = 2048
    }
    private val worker = Executors.newSingleThreadExecutor()
    private var pending: ByteArray? = null

    fun read(uri: Uri?) {
        if (uri?.scheme != "content") return
        worker.execute {
            val found = runCatching {
                val size = BitmapFactory.Options().apply { inJustDecodeBounds = true }
                activity.contentResolver.openInputStream(uri)?.use { BitmapFactory.decodeStream(it, null, size) }
                require(size.outWidth > 0 && size.outHeight > 0)
                val sample = BitmapFactory.Options().apply {
                    inSampleSize = 1
                    while (maxOf(size.outWidth, size.outHeight) / inSampleSize > limit) inSampleSize *= 2
                }
                val bitmap = checkNotNull(activity.contentResolver.openInputStream(uri)?.use {
                    BitmapFactory.decodeStream(it, null, sample)
                })
                try {
                    val pixels = IntArray(bitmap.width * bitmap.height)
                    bitmap.getPixels(pixels, 0, bitmap.width, 0, 0, bitmap.width, bitmap.height)
                    RemotePairing.readQR(bitmap.width, bitmap.height, pixels).also { require(it.length <= 4096) }
                } finally { bitmap.recycle() }
            }
            event("netpulse-qr-image", found.fold(
                { JSONObject().put("text", it).toString() },
                { JSONObject().put("error", "没有识别到二维码，请尝试裁剪图片后重试").toString() }
            ))
        }
    }

    fun readCamera(bitmap: android.graphics.Bitmap) {
        worker.execute {
            val decoded = runCatching {
                require(bitmap.width.toLong() * bitmap.height <= limit.toLong() * limit)
                val pixels = IntArray(bitmap.width * bitmap.height)
                bitmap.getPixels(pixels, 0, bitmap.width, 0, 0, bitmap.width, bitmap.height)
                RemotePairing.readQR(bitmap.width, bitmap.height, pixels).also { require(it.length <= 4096) }
            }
            bitmap.recycle()
            event("netpulse-qr-image", decoded.fold(
                { JSONObject().put("text", it).toString() },
                { JSONObject().put("error", "未识别配对二维码，请靠近屏幕再拍或手动输入").toString() }
            ))
        }
    }

    fun save(encoded: String) {
        val bytes = runCatching {
            require(encoded.length <= 1024 * 1024)
            Base64.decode(encoded.removePrefix("data:image/png;base64,"), Base64.NO_WRAP).also {
                require(it.size > 8 && it.take(4).map(Byte::toInt) == listOf(-119, 80, 78, 71))
            }
        }.getOrElse {
            event("netpulse-qr-saved", "二维码图片格式无效")
            return
        }
        if (Build.VERSION.SDK_INT <= 28 && activity.checkSelfPermission(Manifest.permission.WRITE_EXTERNAL_STORAGE) != PackageManager.PERMISSION_GRANTED) {
            pending = bytes
            activity.requestPermissions(arrayOf(Manifest.permission.WRITE_EXTERNAL_STORAGE), PermissionCode)
        } else write(bytes)
    }

    fun permission(granted: Boolean) {
        val bytes = pending ?: return
        pending = null
        if (granted) write(bytes) else event("netpulse-qr-saved", "未授权保存照片")
    }

    private fun write(bytes: ByteArray) {
        worker.execute {
            val ok = runCatching {
                val name = "NetPulse-QR-" + System.currentTimeMillis() + ".png"
                if (Build.VERSION.SDK_INT >= 29) {
                    val resolver = activity.contentResolver
                    val values = ContentValues().apply {
                        put(MediaStore.Images.Media.DISPLAY_NAME, name)
                        put(MediaStore.Images.Media.MIME_TYPE, "image/png")
                        put(MediaStore.Images.Media.RELATIVE_PATH, Environment.DIRECTORY_PICTURES + "/NetPulse")
                        put(MediaStore.Images.Media.IS_PENDING, 1)
                    }
                    val uri = checkNotNull(resolver.insert(MediaStore.Images.Media.EXTERNAL_CONTENT_URI, values))
                    try {
                        checkNotNull(resolver.openOutputStream(uri)).use { it.write(bytes) }
                        resolver.update(uri, ContentValues().apply { put(MediaStore.Images.Media.IS_PENDING, 0) }, null, null)
                    } catch (e: Exception) {
                        resolver.delete(uri, null, null)
                        throw e
                    }
                } else {
                    @Suppress("DEPRECATION")
                    val dir = File(Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_PICTURES), "NetPulse")
                    check(dir.isDirectory || dir.mkdirs())
                    val f = File(dir, name)
                    f.writeBytes(bytes)
                    MediaScannerConnection.scanFile(activity, arrayOf(f.absolutePath), arrayOf("image/png"), null)
                }
            }.isSuccess
            event("netpulse-qr-saved", if (ok) "二维码已保存至相册" else "无法保存二维码，请检查存储权限")
        }
    }
    fun close() { worker.shutdownNow() }
}
