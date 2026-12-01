package org.netpulse.mobile

import android.content.ClipData
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Bundle
import android.webkit.WebResourceResponse
import androidx.activity.ComponentActivity
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.content.FileProvider
import java.io.File
import java.io.InputStream
import java.util.UUID
import java.util.concurrent.Executors

internal class FieldMedia(private val activity: ComponentActivity, saved: Bundle?,
                         private val evaluate: (String) -> Unit, private val event: (String, String) -> Unit) {
    private val worker = Executors.newSingleThreadExecutor()
    private val cameraDir = File(activity.cacheDir, "field-camera").apply { mkdirs() }
    private val outputDir = File(activity.cacheDir, "field-imports").apply { mkdirs() }
    private val uuid = Regex("[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}")
    private var kind = saved?.getString("field.kind").orEmpty()
    private var id = saved?.getString("field.id")?.takeIf { uuid.matches(it) }.orEmpty()
    private var restoringUri = saved?.getString("field.uri")?.let(Uri::parse)
    private var processing = saved?.getBoolean("field.processing") ?: false
    @Volatile private var closed = false
    @Volatile private var activeInput: InputStream? = null
    @Volatile private var result: File? = null
    private var listening = false
    private var epoch = 0
    private var issued = false

    private val capture = activity.registerForActivityResult(object : ActivityResultContracts.TakePicture() {
        override fun createIntent(context: Context, input: Uri): Intent = super.createIntent(context, input).apply {
            clipData = ClipData.newRawUri("photo", input)
            addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_GRANT_WRITE_URI_PERMISSION)
        }
    }) { ok ->
        if (kind == "camera") {
            revokeCamera()
            if (ok) process(null) else cancel()
        }
    }
    private val image = activity.registerForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (kind == "photo") { if (uri != null) process(uri) else cancel() }
    }
    private val drawing = activity.registerForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (kind == "dxf") { if (uri != null) process(uri) else cancel() }
    }

    init {
        // Only files inside our two private directories, with generated names, can be restored.
        val done = saved?.getBoolean("field.done") ?: false
        if (id.isNotEmpty() && kind in setOf("camera", "photo", "dxf")) {
            if (done) { if (target().isFile) result = target() else clear() }
            else if (processing) process(restoringUri)
        } else { id = ""; kind = ""; processing = false }
        val cutoff = System.currentTimeMillis() - 86400000
        for (dir in listOf(cameraDir, outputDir)) dir.listFiles()?.filter { it.isFile &&
            it.name.substringBefore('.') != id && it.lastModified() < cutoff }?.forEach { it.delete() }
    }
    private fun camera() = File(cameraDir, "$id.jpg")
    private fun uri() = FileProvider.getUriForFile(activity, activity.packageName + ".field-media", camera())
    private fun target() = File(outputDir, id + if (kind == "dxf") ".dxf" else ".jpg")
    private fun revokeCamera() {
        if (id.isNotEmpty() && kind == "camera") runCatching {
            activity.revokeUriPermission(uri(), Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_GRANT_WRITE_URI_PERMISSION)
        }
    }

    fun pick(type: String) {
        if (kind.isNotEmpty()) { event("netpulse-error", "请先完成当前底图选择"); return }
        kind = type
        id = UUID.randomUUID().toString()
        listening = true
        try {
            when (kind) {
                "camera" -> {
                    check(camera().createNewFile()) { "无法创建拍照文件" }
                    capture.launch(uri())
                }
                "photo" -> image.launch(arrayOf("image/*"))
                "dxf" -> drawing.launch(arrayOf("*/*"))
            }
        } catch (_: Exception) { clear(); event("netpulse-error", "无法打开系统相机或文件选择器") }
    }
    private fun cancel() {
        val label = if (kind == "dxf") "dxf" else "photo"
        clear()
        event("netpulse-pick-cancel", label)
    }

    private fun process(source: Uri?) {
        if (source != null && source.scheme != "content") {
            clear(); event("netpulse-error", "请选择系统文件提供程序中的文件"); return
        }
        processing = true
        restoringUri = source
        val type = kind
        val requestId = id
        val captured = camera()
        val dest = target()
        worker.execute {
            var scratch: File? = null
            var normalized: File? = null
            try {
                val file = if (type == "camera") captured else {
                    val tmp = File.createTempFile("read-", ".tmp", outputDir)
                    scratch = tmp
                    val stream = checkNotNull(source?.let { activity.contentResolver.openInputStream(it) }) { "无法读取所选文件" }
                    activeInput = stream
                    stream.use {
                        check(!closed) { "读取已取消" }
                        FieldFiles.copy(it, tmp, if (type == "dxf") FieldFiles.resultLimit else FieldFiles.photoInputLimit)
                    }
                    activeInput = null
                    tmp
                }
                val temp = File.createTempFile("ready-", ".tmp", outputDir)
                normalized = temp
                if (type == "dxf") FieldFiles.dxf(file, temp) else FieldFiles.jpeg(file, temp)
                activity.runOnUiThread {
                    if (closed || id != requestId) { temp.delete(); return@runOnUiThread }
                    if (!temp.renameTo(dest)) {
                        temp.delete(); clear(); event("netpulse-error", "无法保存底图"); return@runOnUiThread
                    }
                    if (type == "camera") captured.delete()
                    processing = false
                    restoringUri = null
                    result = dest
                    dispatch()
                }
                normalized = null  // UI callback owns this file now.
            } catch (_: OutOfMemoryError) {
                activity.runOnUiThread {
                    if (!closed && id == requestId) { clear(); event("netpulse-error", "可用内存不足，请选择分辨率较小的照片") }
                }
            } catch (e: Exception) {
                activity.runOnUiThread {
                    if (!closed && id == requestId) { clear(); event("netpulse-error", e.localizedMessage ?: "无法读取底图") }
                }
            } finally { activeInput = null; scratch?.delete(); normalized?.delete() }
        }
    }
    fun listen(enabled: Boolean) {
        listening = enabled
        epoch++
        issued = false
        if (enabled) dispatch()
    }

    private fun dispatch() {
        if (result == null || !listening || issued || closed) return
        issued = true
        val photo = kind != "dxf"
        val onLoad = if (photo) """
            var reader=new FileReader();
            reader.onload=function(){send('netpulse-base-photo',reader.result)};
            reader.onerror=fail; reader.readAsDataURL(x.response);
        """ else """send('netpulse-dxf',x.responseText)"""
        // Keep large payloads off the WebView bridge. The private URL works only in the packaged document.
        evaluate("""(function(){
            function ack(ok){window.NetPulseNative.finishFieldPick('$id',$epoch,ok)}
            function send(name,detail){window.dispatchEvent(new CustomEvent(name,{detail:detail})); ack(true)}
            function fail(){ack(false)}
            var x=new XMLHttpRequest(); x.open('GET','/_field/$id');
            ${if (photo) "x.responseType='blob';" else "x.overrideMimeType('text/plain; charset=utf-8');"}
            x.onload=function(){if(x.status!==200){fail();return} $onLoad};
            x.onerror=fail;x.send();
        })()""")
    }
    fun finish(key: String, generation: Int, ok: Boolean) {
        if (id != key || epoch != generation || !listening || !issued) return
        clear()
        if (!ok) event("netpulse-error", "读取底图失败，请重新选择")
    }
    fun serve(path: String): WebResourceResponse? {
        val file = result ?: return null
        if (closed || path != "/_field/" + file.nameWithoutExtension) return null
        val dxf = file.extension == "dxf"
        return runCatching { WebResourceResponse(if (dxf) "text/plain" else "image/jpeg", if (dxf) "utf-8" else null,
            200, "OK", mapOf("Cache-Control" to "no-store","X-Content-Type-Options" to "nosniff"), file.inputStream()) }.getOrNull()
    }
    private fun clear() {
        revokeCamera()
        if (kind == "camera" && id.isNotEmpty()) camera().delete()
        result?.delete()
        result = null
        id = ""; kind = ""; processing = false; restoringUri = null; issued = false
    }
    fun save(out: Bundle) {
        out.putString("field.kind", kind); out.putString("field.id", id)
        out.putBoolean("field.processing", processing); out.putBoolean("field.done", result != null)
        out.putString("field.uri", restoringUri?.toString())
    }
    fun close(keepPending: Boolean) {
        closed = true
        runCatching { activeInput?.close() }
        worker.shutdownNow()
        if (!keepPending) clear()
    }
}
