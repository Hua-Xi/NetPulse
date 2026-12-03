package org.netpulse.mobile

import android.app.Activity
import android.content.ClipData
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.provider.OpenableColumns
import android.provider.Settings
import androidx.core.content.FileProvider
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.util.UUID
import java.util.concurrent.Executors

internal class DropDocuments(
    private val activity: Activity,
    saved: Bundle?,
    private val importXml: (File) -> Unit,
    private val event: (String, String) -> Unit
) {
    private val worker = Executors.newSingleThreadExecutor()
    private val inbox = File(activity.filesDir, "p2pdrop/inbox")
    private val outbox = File(activity.filesDir, "p2pdrop/outbox")
    private var pendingId = saved?.getString("dropId") ?: ""
    private var pendingName = saved?.getString("dropName") ?: ""
    private var request = saved?.getInt("dropRequest") ?: 0
    @Volatile private var copying = false
    @Volatile private var closed = false

    companion object {
        private const val PICK = 83
        private const val SAVE = 84
        private const val INSTALL = 85
        private const val FILE_EVENT = "netpulse-drop-file"
        private const val ACTION_EVENT = "netpulse-drop-action"
    }

    private fun notify(eventName: String, value: JSONObject) {
        if (!closed) event(eventName, value.toString())
    }

    private fun attempt(eventName: String, action: () -> Unit) {
        try { action() }
        catch (e: Exception) {
            notify(eventName, JSONObject().put("error", if (e is IllegalArgumentException) e.message else "文件操作未完成，请检查系统权限、可用空间与系统文件选择器"))
        }
    }

    private fun launch(intent: Intent, code: Int) {
        require(request == 0 && !copying) { "请先完成当前文件操作" }
        activity.startActivityForResult(intent, code)
        request = code
    }

    fun pick() = attempt(FILE_EVENT) {
        launch(Intent(Intent.ACTION_OPEN_DOCUMENT).setType("*/*").addCategory(Intent.CATEGORY_OPENABLE)
            .putExtra(Intent.EXTRA_ALLOW_MULTIPLE, true), PICK)
    }

    fun action(id: String, name: String, action: String) = attempt(ACTION_EVENT) {
        require(request == 0 && !copying) { "请先完成当前文件操作" }
        val file = DropFiles.resolve(inbox, id, name)
        require(file.isFile) { "接收文件已被移除" }
        pendingId = id
        pendingName = name
        when (action) {
            "save" -> launch(Intent(Intent.ACTION_CREATE_DOCUMENT).setType("application/octet-stream")
                .addCategory(Intent.CATEGORY_OPENABLE).putExtra(Intent.EXTRA_TITLE, name), SAVE)
            "recovery" -> {
                require(name.endsWith(".xml", true)) { "请选择 XML 原件" }
                importXml(file)
            }
            "install" -> {
                require(name.endsWith(".apk", true)) { "请选择 APK 安装包" }
                install(file, false)
            }
            else -> throw IllegalArgumentException("不支持的文件操作")
        }
    }

    private fun install(file: File, fromSettings: Boolean) {
        val allowed = Build.VERSION.SDK_INT < 26 || activity.packageManager.canRequestPackageInstalls()
        when (DropFiles.installationStep(Build.VERSION.SDK_INT, allowed, fromSettings)) {
            DropFiles.InstallStep.SETTINGS -> {
                launch(Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, Uri.parse("package:" + activity.packageName)), INSTALL)
                return
            }
            DropFiles.InstallStep.DENIED -> throw IllegalArgumentException("系统尚未允许 NetPulse 安装应用")
            DropFiles.InstallStep.SYSTEM_INSTALLER -> Unit
        }
        val uri = FileProvider.getUriForFile(activity, activity.packageName + ".field-media", file)
        activity.startActivity(Intent(Intent.ACTION_VIEW).setDataAndType(uri, "application/vnd.android.package-archive")
            .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION).apply { clipData = ClipData.newRawUri("APK", uri) })
        notify(ACTION_EVENT, JSONObject().put("ok", true))
    }

    fun result(code: Int, selection: Intent?): Boolean {
        if (code !in PICK..INSTALL) return false
        if (code != request) return true
        request = 0
        val eventName = if (code == PICK) FILE_EVENT else ACTION_EVENT
        if (code == INSTALL) {
            attempt(ACTION_EVENT) {
                val apk = DropFiles.resolve(inbox, pendingId, pendingName)
                require(apk.isFile && apk.name.endsWith(".apk", true)) { "安装包已失效" }
                install(apk, true)
            }
        } else if (selection == null) notify(eventName, JSONObject().put("cancelled", true))
        else {
            val clip = selection.clipData
            val uris = if (clip != null) (0 until minOf(clip.itemCount, 11)).mapNotNull { clip.getItemAt(it).uri }.distinct()
                else listOfNotNull(selection.data)
            if (code == PICK && (uris.isEmpty() || uris.size > 10 || (clip?.itemCount ?: 0) > 10)) {
                notify(FILE_EVENT, JSONObject().put("error", "一次可选择 1 至 10 个文件"))
                return true
            }
            val id = pendingId
            val name = pendingName
            copying = true
            worker.execute {
                try { attempt(eventName) {
                    if (code == PICK) {
                        val files = JSONArray()
                        uris.forEachIndexed { index, uri ->
                            val file = try {
                                require(uri.scheme == "content") { "请选择系统文档" }
                                stage(uri)
                            } catch (e: Exception) {
                                JSONObject().put("name", "第 ${index + 1} 个文件").put("problem",
                                    if (e is IllegalArgumentException) e.message else "读取失败，请核对文件权限和可用空间")
                            }
                            files.put(file)
                        }
                        notify(FILE_EVENT, JSONObject().put("files", files))
                    } else {
                        val uri = requireNotNull(uris.firstOrNull()) { "请选择保存位置" }
                        require(uri.scheme == "content") { "请选择系统文档" }
                        val source = DropFiles.resolve(inbox, id, name)
                        source.inputStream().use { input ->
                            requireNotNull(activity.contentResolver.openOutputStream(uri, "wt")).use { output ->
                                DropFiles.copy(input, output)
                            }
                        }
                        notify(eventName, JSONObject().put("ok", true))
                    }
                } } finally { copying = false }
            }
        }
        return true
    }

    private fun stage(uri: Uri): JSONObject {
        val resolver = activity.contentResolver
        val name = resolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE), null, null, null)?.use {
            require(it.moveToFirst()) { "无法读取文件资料" }
            val sizeColumn = it.getColumnIndex(OpenableColumns.SIZE)
            if (sizeColumn >= 0 && !it.isNull(sizeColumn)) require(it.getLong(sizeColumn) <= DropFiles.limit) { "文件超过快传大小上限" }
            it.getString(it.getColumnIndexOrThrow(OpenableColumns.DISPLAY_NAME))
        } ?: throw IllegalArgumentException("无法取得文件名")
        val id = UUID.randomUUID().toString().replace("-", "")
        val dest = DropFiles.resolve(outbox, id, name)
        require(dest.parentFile!!.mkdirs()) { "无法准备待发送文件" }
        try {
            requireNotNull(resolver.openInputStream(uri)).use { input ->
                dest.outputStream().use { output -> DropFiles.copy(input, output) }
            }
            if (closed) throw InterruptedException()
            return JSONObject().put("id", id).put("name", name)
        } catch (e: Exception) {
            dest.delete()
            dest.parentFile?.delete()
            throw e
        }
    }

    fun save(state: Bundle) {
        state.putInt("dropRequest", request)
        state.putString("dropId", pendingId)
        state.putString("dropName", pendingName)
    }

    fun close() {
        closed = true
        worker.shutdownNow()
    }
}
