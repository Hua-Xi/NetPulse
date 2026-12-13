package org.netpulse.mobile

import android.app.Activity
import android.content.Intent
import android.net.Uri
import android.provider.OpenableColumns
import android.content.ClipData
import androidx.core.content.FileProvider
import java.io.File
import org.json.JSONObject
import android.webkit.WebResourceResponse
import java.io.ByteArrayOutputStream
import java.io.InputStream
import java.net.HttpURLConnection
import java.net.Proxy
import java.net.URL
import java.util.UUID
import java.util.concurrent.Executors

internal class DocumentTransfer(private val activity: Activity, private val connection: () -> Connection?,
                                private val evaluate: (String) -> Unit, private val error: (String) -> Unit,
                                private val event: (String, String) -> Unit) {
    companion object {
        const val IMPORT = 51
        const val SOR = 52
        const val EXPORT = 53
        const val PNG = 54
        const val REPORT = 55
        const val SHARE_FILE = 56
        const val PLAYBOOK_IMPORT = 57
        const val PLAYBOOK_EXPORT = 58
        const val LINK_PICK = 59
        const val RECOVERY_XML = 60
        const val RESUME_IMPORT = 61
        const val RESUME_EXPORT = 62
        const val PLATFORM = 63
        const val ISSUES = 64
        const val RESUME_LIMIT = 384 * 1024
        const val LIMIT = 16 * 1024 * 1024
    }
    private val worker = Executors.newSingleThreadExecutor()
    @Volatile private var closed = false
    private var pending = 0
    private var exportBytes: ByteArray? = null
    private var incoming: Pair<String, ByteArray>? = null

    @Volatile private var currentShare = ""
    @Volatile var shareDismissed = false
        private set
    private var sharePayload = JSONObject()

    @Synchronized fun sharedXml(): JSONObject = sharePayload

    @Synchronized fun dismissXml(id: String) {
        if (id == currentShare) {
            sharePayload = JSONObject()
            shareDismissed = true
        }
    }

    @Synchronized fun acceptSharedXml(intent: Intent?) {
        if (closed || intent?.action != Intent.ACTION_SEND) return
        val id = UUID.randomUUID().toString()
        currentShare = id
        shareDismissed = false
        sharePayload = JSONObject()
        worker.execute {
            if (closed || currentShare != id) return@execute
            val result = try {
                @Suppress("DEPRECATION")
                val stream = intent.getParcelableExtra<Uri>(Intent.EXTRA_STREAM)
                val clip = intent.clipData
                require((clip?.itemCount ?: 0) <= 1) { "请每次分享一份 XML 文件。" }
                val clipUri = clip?.takeIf { it.itemCount == 1 }?.getItemAt(0)?.uri
                require(stream == null || clipUri == null || stream == clipUri) { "分享内容包含多个不同文件，请只选一份 XML。" }
                val uri = stream ?: clipUri
                require(uri != null && uri.scheme == "content" && !uri.authority.isNullOrEmpty()) { "请从文件管理器或微信分享 XML 原文件。" }
                require(!uri.authority!!.equals(activity.packageName + ".field-media", true)) { "请从系统文件选择器打开本应用保存的材料。" }
                recoveryXml(uri, intent.type.orEmpty())
            } catch (ex: IllegalArgumentException) {
                JSONObject().put("error", ex.message?.take(128) ?: "请选择 XML 文件。")
            } catch (_: Exception) {
                JSONObject().put("error", "无法读取分享文件，请重新分享并允许读取，或从文件管理器选择原件。")
            }
            synchronized(this) {
                if (closed || id != currentShare) return@execute
                sharePayload = result.put("id", id)
            }
            event("netpulse-shared-xml", "")
        }
    }

    @Synchronized fun acceptDropXml(file: File) {
        if (closed) return
        val id = UUID.randomUUID().toString()
        currentShare = id
        shareDismissed = false
        sharePayload = JSONObject()
        worker.execute {
            val payload = try {
                val raw = readBounded(file.inputStream(), 128 * 1024)
                require(raw.isNotEmpty())
                JSONObject().put("name", file.name).put("data", android.util.Base64.encodeToString(raw, android.util.Base64.NO_WRAP))
            } catch (_: Exception) { JSONObject().put("error", "无法读取接收的 XML，请核对文件大小（上限 128 KiB）") }
            synchronized(this) {
                if (closed || id != currentShare) return@execute
                sharePayload = payload.put("id", id)
            }
            event("netpulse-shared-xml", "")
        }
    }

    private fun recoveryXml(uri: Uri, shareType: String? = null): JSONObject {
        val resolver = activity.contentResolver
        val displayName = resolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use {
            if (it.moveToFirst()) it.getString(0) else null
        }
        if (shareType != null) {
            val mime = resolver.getType(uri).orEmpty().substringBefore(';')
            val types = listOf(mime, shareType.substringBefore(';'))
            require(types.any { it.equals("application/xml", true) || it.equals("text/xml", true) } ||
                displayName?.endsWith(".xml", ignoreCase = true) == true) { "仅支持分享 XML 文件。" }
        }
        val bytes = readBounded(requireNotNull(resolver.openInputStream(uri)) { "无法读取 XML 文件。" }, 128 * 1024)
        require(bytes.isNotEmpty()) { "XML 文件为空。" }
        return JSONObject().put("name", displayName?.take(160) ?: "设备找回材料.xml")
            .put("data", android.util.Base64.encodeToString(bytes, android.util.Base64.NO_WRAP))
    }

    fun pick(kind: Int, json: String? = null) {
        if (closed) return
        if (pending != 0) {
            if (kind == SHARE_FILE || kind == RECOVERY_XML || kind == PLATFORM || kind == ISSUES) notifyFile(kind, false, "请先完成当前文件操作")
            else if (kind == RESUME_IMPORT || kind == RESUME_EXPORT) error("请先完成当前文件操作")
            return
        }
        if (json != null) {
            val bytes = json.toByteArray(Charsets.UTF_8)
            if (kind == RESUME_EXPORT && bytes.size > RESUME_LIMIT) { error("续查卡超过 384 KiB"); return }
            if (bytes.size > LIMIT) { error("交接包超过 16 MiB"); return }
            exportBytes = bytes
        }
        val intent = if (kind == EXPORT || kind == PLAYBOOK_EXPORT || kind == RESUME_EXPORT) Intent(Intent.ACTION_CREATE_DOCUMENT).setType("application/json")
            .putExtra(Intent.EXTRA_TITLE, when (kind) { RESUME_EXPORT -> "排障续查卡.netpulse-resume.json"; PLAYBOOK_EXPORT -> "NetPulse.netpulse-playbook.json"; else -> "NetPulse.netpulse.json" }) else Intent(Intent.ACTION_OPEN_DOCUMENT).setType("*/*")
        if (kind == PLAYBOOK_IMPORT) intent.putExtra(Intent.EXTRA_ALLOW_MULTIPLE, true)
        pending = kind
        try { activity.startActivityForResult(intent.addCategory(Intent.CATEGORY_OPENABLE), kind) }
        catch (_: android.content.ActivityNotFoundException) { pending = 0; exportBytes = null; if (kind == SHARE_FILE || kind == RECOVERY_XML || kind == PLATFORM || kind == ISSUES) notifyFile(kind, false, "设备缺少系统文件选择器") else error("设备缺少系统文件选择器") }
    }

    // Decode away from the UI thread; the user chooses a destination before anything is written.
    fun exportPng(input: String, filename: String) {
        require(input.length <= ((LIMIT + 2) / 3) * 4 + 22)
        val bytes = android.util.Base64.decode(input.removePrefix("data:image/png;base64,"), android.util.Base64.NO_WRAP)
        require(bytes.size in 33..LIMIT && bytes.copyOfRange(0, 8).contentEquals(
            byteArrayOf(0x89.toByte(), 0x50, 0x4e, 0x47, 13, 10, 26, 10)))
        val name = filename.removeSuffix(".png").filter { it.isLetterOrDigit() || it in "-_ " }
            .take(80).trim().ifBlank { "NetPulse-巡检" } + ".png"
        activity.runOnUiThread {
            if (closed) return@runOnUiThread
            if (pending != 0) { error("请先完成当前文件选择"); return@runOnUiThread }
            pending = PNG
            exportBytes = bytes
            val intent = Intent(Intent.ACTION_CREATE_DOCUMENT).setType("image/png").addCategory(Intent.CATEGORY_OPENABLE)
                .putExtra(Intent.EXTRA_TITLE, name)
            try { activity.startActivityForResult(intent, PNG) }
            catch (_: android.content.ActivityNotFoundException) { pending = 0; exportBytes = null; error("设备缺少系统文件选择器") }
        }
    }

    private fun readBounded(input: InputStream, limit: Int = LIMIT): ByteArray = input.use {
        val out = ByteArrayOutputStream()
        val buffer = ByteArray(32768)
        while (true) {
            val n = it.read(buffer)
            if (n < 0) break
            require(n <= limit - out.size()) { "文件超过大小限制" }
            out.write(buffer, 0, n)
        }
        out.toByteArray()
    }

    private fun notifyFile(code: Int, ok: Boolean, message: String = "", cancelled: Boolean = false, name: String = "") {
        val details = JSONObject().put("ok", ok).put("cancelled", cancelled)
        if (message.isNotEmpty()) details.put("error", message)
        if (name.isNotEmpty()) details.put("name", name)
        if (!closed) event(when (code) { ISSUES -> "netpulse-issues-picker"; PLATFORM -> "netpulse-platform-picker"; SHARE_FILE -> "netpulse-share-file"; RECOVERY_XML -> "netpulse-recovery-xml"; else -> "netpulse-document" }, details.toString())
    }

    fun fieldReport(kind: String, encoded: String, share: Boolean, originalName: String? = null) {
        // JS bridge calls are serialized off the UI thread.
        val info = when (kind) {
            "issues" -> "application/json" to "现场整改.netpulse-issues.json"
            "l3-json" -> "application/json" to "三层设备盘点.json"
            "watchfield-html" -> "text/html" to "现场网络与监控体检报告.html"
            "watchdiag-txt" -> "text/plain" to "监控诊断单.txt"
            "l3-csv" -> "text/csv" to "三层设备盘点.csv"
            "recovery-xml" -> "application/xml" to "设备找回申请.xml"
            "recovery-zip" -> "application/zip" to "海康400申请.zip"
            "handover-png" -> "image/png" to "现场验收汇总图.png"
            "recovery-png" -> "image/png" to "设备恢复二维码.png"
            "recovery-jpeg" -> "image/jpeg" to "设备恢复二维码.jpg"
            "pcapng" -> "application/octet-stream" to "二层采集.pcapng"
            "tftp" -> "application/octet-stream" to "现场设备-配置.bin"
            "dxf" -> "application/dxf" to "平面图.dxf"
            "playbook" -> "application/json" to "排障树.netpulse-playbook.json"
            "html" -> "text/html" to "巡检时间胶囊.html"
            "xlsx" -> "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" to "现场交接台账.xlsx"
            else -> { notifyFile(REPORT, false, "不支持此报告格式"); return }
        }
        val limit = when (kind) { "issues" -> 3 * 1024 * 1024; "recovery-xml" -> 128 * 1024; "recovery-zip" -> 256 * 1024; "recovery-png", "recovery-jpeg" -> 2 * 1024 * 1024; else -> LIMIT }
        val documentName = originalName?.takeIf {
            it.length in 1..160 && it.none { ch -> ch.isISOControl() || ch in "/\\:*?\"<>|" } &&
                (it.substringAfterLast('.', "").equals(info.second.substringAfterLast('.'), ignoreCase = true) ||
                    (kind == "recovery-jpeg" && it.endsWith(".jpeg", ignoreCase = true)))
        } ?: "NetPulse-" + info.second
        val bytes = runCatching {
            require(encoded.isNotEmpty() && encoded.length <= (limit + 2) / 3 * 4)
            android.util.Base64.decode(encoded, android.util.Base64.DEFAULT).also { require(it.size in 1..limit) }
        }.getOrElse { notifyFile(REPORT, false, "报告为空、受损或超过 16 MiB"); return }
        deliverReport(kind, info, documentName, bytes, share)
    }

    fun hikvision400(challenge: String, serial: String, share: Boolean) {
        if (challenge.length !in 16..2048 || !Regex("[A-Za-z0-9+/]+={0,2}").matches(challenge) ||
            runCatching { android.util.Base64.decode(challenge, android.util.Base64.NO_WRAP) }.isFailure) {
            notifyFile(REPORT, false, "设备申请串须为 16–2048 字节的单行 Base64")
            return
        }
        if (!Regex("[!-~]{7,55}[A-Za-z0-9]{9}").matches(serial)) {
            notifyFile(REPORT, false, "请核对完整设备序列号和末 9 位短序列号")
            return
        }
        val name = serial.takeLast(9) + ".xml"
        val bytes = (challenge + serial).toByteArray(Charsets.US_ASCII)
        deliverReport("hikvision-400", "application/xml" to "海康400申请.xml", name, bytes, share)
    }

    private fun deliverReport(kind: String, info: Pair<String, String>, documentName: String, bytes: ByteArray, share: Boolean) {
        if (share) {
            val result = runCatching {
                val dir = File(activity.cacheDir, "field-reports").also { it.mkdirs() }
                dir.listFiles()?.filter { it.lastModified() < System.currentTimeMillis() - 86400000L }?.forEach { it.deleteRecursively() }
                val file = if (kind == "hikvision-400" || kind == "recovery-xml") {
                    val folder = File(dir, java.util.UUID.randomUUID().toString())
                    check(folder.mkdir())
                    File(folder, documentName)
                } else File.createTempFile("NetPulse-", "-" + info.second, dir)
                file.writeBytes(bytes)
                val uri = FileProvider.getUriForFile(activity, activity.packageName + ".field-media", file)
                Intent(Intent.ACTION_SEND).setType(info.first).putExtra(Intent.EXTRA_STREAM, uri)
                    .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION).also { it.clipData = ClipData.newRawUri("NetPulse", uri) }
            }
            activity.runOnUiThread {
                if (!closed) runCatching { activity.startActivity(Intent.createChooser(result.getOrThrow(), "分享" + info.second)); notifyFile(REPORT, true) }
                    .onFailure { notifyFile(REPORT, false, "系统无法分享此报告") }
            }
        } else activity.runOnUiThread {
            if (closed) return@runOnUiThread
            if (pending != 0) { notifyFile(REPORT, false, "请先完成当前文件选择"); return@runOnUiThread }
            pending = REPORT
            exportBytes = bytes
            runCatching { activity.startActivityForResult(Intent(Intent.ACTION_CREATE_DOCUMENT).setType(info.first)
                .addCategory(Intent.CATEGORY_OPENABLE).putExtra(Intent.EXTRA_TITLE, documentName), REPORT) }
                .onFailure { pending = 0; exportBytes = null; notifyFile(REPORT, false, "设备缺少系统文件选择器") }
        }
    }

    private fun sendPickedFile(uri: Uri): String {
        val c = checkNotNull(connection())
        val displayName = activity.contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use {
            if (it.moveToFirst()) it.getString(0) else null
        } ?: "现场文件"
        val name = displayName.substringAfterLast('/').substringAfterLast('\\').filterNot { it.isISOControl() }.take(180).ifBlank { "现场文件" }
        val endpoint = Uri.parse(c.origin + "/api/fieldtools/share/file").buildUpon().appendQueryParameter("name", name).build()
        val http = URL(endpoint.toString()).openConnection(Proxy.NO_PROXY) as HttpURLConnection
        try {
            http.connectTimeout = 2500
            http.readTimeout = 30000
            http.instanceFollowRedirects = false
            http.requestMethod = "POST"
            http.setRequestProperty("Origin", c.origin)
            http.setRequestProperty("X-NetPulse-Token", c.token)
            http.setRequestProperty("Content-Type", "application/octet-stream")
            http.doOutput = true
            // Stage the complete selection before publishing. A cancelled or oversized read must not publish a prefix.
            val temp = File.createTempFile("share-import-", ".tmp", activity.cacheDir)
            try {
                activity.contentResolver.openInputStream(uri)?.use { input ->
                    temp.outputStream().use { out ->
                        val buffer = ByteArray(32768)
                        var size = 0
                        while (true) {
                            val n = input.read(buffer)
                            if (n < 0) break
                            require(!closed && n <= 32 * 1024 * 1024 - size) { "文件超过 32 MiB 或选择已结束" }
                            out.write(buffer, 0, n)
                            size += n
                        }
                    }
                } ?: throw IllegalArgumentException("无法读取文件")
                http.setFixedLengthStreamingMode(temp.length())
                http.outputStream.use { out -> temp.inputStream().use { it.copyTo(out) } }
                check(http.responseCode in 200..299) { "本机核心未接受文件，请关闭上一次共享后再试" }
            } finally { temp.delete() }
        } finally { http.disconnect() }
        return name
    }

    private fun safeExport(): ByteArray {
        val c = checkNotNull(connection()) { "核心已退出" }
        val http = URL(c.origin + "/api/export").openConnection(Proxy.NO_PROXY) as HttpURLConnection
        return try {
            http.connectTimeout = 2000
            http.readTimeout = 5000
            http.instanceFollowRedirects = false
            http.setRequestProperty("Origin", c.origin)
            http.setRequestProperty("X-NetPulse-Token", c.token)
            check(http.responseCode == 200) { "无法导出现场包" }
            readBounded(http.inputStream)
        } finally { http.disconnect() }
    }

    private fun readPlaybooks(first: Uri, clip: ClipData?): ByteArray {
        require((clip?.itemCount ?: 1) <= 64) { "每次最多选择 64 个文件" }
        val selected = linkedSetOf(first)
        if (clip != null) for (i in 0 until clip.itemCount) {
            selected.add(requireNotNull(clip.getItemAt(i).uri) { "无法读取所选文档" })
        }
        require(selected.size <= 64) { "每次最多选择 64 个文件" }
        val files = org.json.JSONArray()
        var remaining = 4 * 1024 * 1024
        for (item in selected) {
            require(item.scheme == "content") { "请选择系统提供的文档" }
            val name = activity.contentResolver.query(item, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use {
                if (it.moveToFirst()) it.getString(0) else null
            } ?: "剧本"
            val bytes = readBounded(requireNotNull(activity.contentResolver.openInputStream(item)) { "无法读取 $name" }, remaining)
            remaining -= bytes.size
            files.put(JSONObject().put("name", name.take(240)).put("data",
                android.util.Base64.encodeToString(bytes, android.util.Base64.NO_WRAP)))
        }
        return files.toString().toByteArray(Charsets.UTF_8)
    }

    fun result(code: Int, uri: Uri?, clip: ClipData? = null) {
        if (pending != code || code !in IMPORT..ISSUES) return
        pending = 0
        val outgoing = exportBytes
        exportBytes = null
        if (uri == null || closed) {
            if (code >= REPORT) notifyFile(code, false, cancelled = true)
            return
        }
        if (uri.scheme != "content") {
            if (code >= REPORT) notifyFile(code, false, "请选择系统提供的文档") else error("请选择系统提供的文档")
            return
        }
        worker.execute {
            try {
                if (code == RECOVERY_XML) {
                    val details = recoveryXml(uri)
                    if (!closed) event("netpulse-recovery-xml", details.toString())
                } else if (code == SHARE_FILE) {
                    val name = sendPickedFile(uri)
                    notifyFile(code, true, name = name)
                } else if (code == EXPORT || code == PLAYBOOK_EXPORT || code == RESUME_EXPORT || code == PNG || code == REPORT) {
                    val bytes = if (code == PNG || code == REPORT || code == RESUME_EXPORT) checkNotNull(outgoing) else outgoing ?: safeExport()
                    activity.contentResolver.openOutputStream(uri, "wt")?.use { it.write(bytes) }
                        ?: throw IllegalArgumentException("无法写入所选位置")
                    if (code == REPORT) notifyFile(code, true) else activity.runOnUiThread {
                        if (!closed) android.widget.Toast.makeText(activity,
                            when (code) { RESUME_EXPORT -> "已保存排障续查卡"; PNG -> "已保存巡检图片"; else -> "已保存现场交接包" }, android.widget.Toast.LENGTH_SHORT).show()
                    }
                } else {
                    val bytes = if (code == PLAYBOOK_IMPORT) readPlaybooks(uri, clip) else readBounded(requireNotNull(activity.contentResolver.openInputStream(uri)) { "无法读取文件" }, if (code == ISSUES) 3 * 1024 * 1024 else if (code == PLATFORM) 8 * 1024 * 1024 else if (code == RESUME_IMPORT) RESUME_LIMIT else LIMIT)
                    val key = UUID.randomUUID().toString()
                    synchronized(this) { if (closed) return@execute; incoming = key to bytes }
                    // Transfer large documents through the WebView resource stream, keeping JS calls small.
                    val sor = code == PLATFORM || code == SOR || code == LINK_PICK
                    val eventName = if (code == PLATFORM) "netpulse-platform-data" else if (code == LINK_PICK) "netpulse-link-pick" else "netpulse-sor"
                    val decode = if (sor) """x.responseType='blob';""" else ""
                    val dispatch = if (sor) """
                        var r=new FileReader(); r.onload=function(){send('$eventName',String(r.result).split(',')[1])};
                        r.onerror=fail; r.readAsDataURL(x.response);
                    """ else if (code == ISSUES) """send('netpulse-issues-file', x.responseText);""" else if (code == RESUME_IMPORT) """send('netpulse-resume-file', x.responseText);""" else if (code == PLAYBOOK_IMPORT) """send('netpulse-playbook-files', x.responseText);""" else """send('netpulse-import', x.responseText);"""
                    evaluate("""(function(){
                        function send(n,d){window.dispatchEvent(new CustomEvent(n,{detail:d}))}
                        function fail(){send('${if (code == ISSUES) "netpulse-issues-picker" else if (code == PLATFORM) "netpulse-platform-picker" else "netpulse-error"}','读取文件失败，请重新选择')}
                        var x=new XMLHttpRequest(); x.open('GET','/_picked/$key'); $decode
                        x.onload=function(){if(x.status!==200){fail();return} $dispatch};
                        x.onerror=fail; x.send();
                    })()""")
                }
            } catch (ex: Exception) {
                if (!closed && (code == PLAYBOOK_IMPORT || code == RESUME_IMPORT || code == RESUME_EXPORT)) error(ex.message ?: "读取剧本失败")
                else if (!closed && code >= REPORT) notifyFile(code, false, when (code) { ISSUES -> "无法读取整改单，请选择不超过 3 MiB 的原文件"; PLATFORM -> "清单无法读取或超过 8 MiB"; SHARE_FILE -> "文件选择失败，请确认文件可读且小于 32 MiB"; RECOVERY_XML -> "读取 XML 失败，请选择不超过 128 KiB 的原文件"; else -> "报告写入失败" })
                else if (!closed) error(ex.message ?: "文件操作失败")
            }
        }
    }

    @Synchronized fun consume(path: String): WebResourceResponse? {
        val payload = incoming ?: return null
        if (path != "/_picked/" + payload.first) return null
        incoming = null
        return WebResourceResponse("application/octet-stream", "utf-8", 200, "OK",
            mapOf("Cache-Control" to "no-store", "X-Content-Type-Options" to "nosniff"), payload.second.inputStream())
    }

    @Synchronized fun close() { closed = true; incoming = null; sharePayload = JSONObject(); exportBytes = null; worker.shutdownNow() }
}
