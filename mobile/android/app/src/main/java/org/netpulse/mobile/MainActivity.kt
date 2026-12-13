package org.netpulse.mobile

import androidx.activity.OnBackPressedCallback
import androidx.activity.ComponentActivity
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.view.WindowCompat
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Intent
import android.graphics.Color
import android.net.Uri
import android.os.Bundle
import android.provider.Settings
import android.speech.tts.TextToSpeech
import android.view.Gravity
import android.webkit.JavascriptInterface
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Button
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.TextView
import org.json.JSONObject
import java.util.Locale

class MainActivity : ComponentActivity() {
    private val qrMedia by lazy { QrMedia(this, ::event) }
    private val qrPicker = registerForActivityResult(ActivityResultContracts.GetContent()) { qrMedia.read(it) }
    private val pairingCamera = registerForActivityResult(ActivityResultContracts.TakePicturePreview()) { bitmap ->
        if (bitmap != null && !closed) qrMedia.readCamera(bitmap)
    }
    private var web: WebView? = null
    private var bootCover: LinearLayout? = null
    private var slowStart: Runnable? = null
    private lateinit var network: FieldNetwork
    private lateinit var core: CoreSession
    private lateinit var legacyPlaybooks: LegacyPlaybooks
    private lateinit var fieldMedia: FieldMedia
    private lateinit var documents: DocumentTransfer
    private lateinit var drops: DropDocuments
    private lateinit var serial: SerialConsole
    private lateinit var vault: CredentialVault
    private var speech: TextToSpeech? = null
    private var runningJobs = ""
    private var notificationAsked = false
    private var speechReady = false
    @Volatile private var closed = false
    private val prefs by lazy { getSharedPreferences("display", MODE_PRIVATE) }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        // Let adjustResize handle the keyboard in this non-edge-to-edge window.
        WindowCompat.setDecorFitsSystemWindows(window, true)
        legacyPlaybooks = LegacyPlaybooks(this) { event("netpulse-legacy-playbooks") }
        core = TaskRuntime.attach(applicationContext, this)
        serial = SerialConsole(applicationContext)
        vault = CredentialVault(applicationContext)
        network = FieldNetwork(this, { event("netpulse-wifi") }) { snapshot ->
            core.publishNetwork(snapshot) { event("netpulse-network") }
        }
        documents = DocumentTransfer(this, { core.connection }, ::script, { event("netpulse-error", it) }, ::event)
        drops = DropDocuments(this, savedInstanceState, documents::acceptDropXml, ::event)
        if (savedInstanceState?.getBoolean("shareDismissed") != true) documents.acceptSharedXml(intent)
        fieldMedia = FieldMedia(this, savedInstanceState, ::script, ::event)
        val page = SystemWebView.create(this) ?: run {
            showStatus(SystemWebView.guidance, true, "重试")
            return
        }
        web = page
        page.setBackgroundColor(Color.rgb(16, 26, 34))
        with(page.settings) {
            javaScriptEnabled = true
            domStorageEnabled = true
            allowFileAccess = false
            allowContentAccess = false
            javaScriptCanOpenWindowsAutomatically = false
            setSupportMultipleWindows(false)
        }
        page.webViewClient = LocalPages()
        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            private var waitingForPage = false

            private fun systemBack() {
                isEnabled = false
                try { onBackPressedDispatcher.onBackPressed() } finally { isEnabled = true }
            }

            override fun handleOnBackPressed() {
                val origin = core.connection?.origin
                if (origin == null || page.url?.substringBefore('#') != "$origin/app/index.html") {
                    systemBack()
                    return
                }
                if (waitingForPage) return
                waitingForPage = true
                page.evaluateJavascript(
                    "window.dispatchEvent(new CustomEvent('netpulse-hardware-back',{cancelable:true}))"
                ) { passToSystem ->
                    waitingForPage = false
                    if (!closed && passToSystem != "false") systemBack()
                }
            }
        })
        showStatus("正在启动本机诊断核心…", false)
        TaskRuntime.start(core, {
            val live = core.connection ?: return@start
            page.addJavascriptInterface(Bridge(), "NetPulseNative")
            if (closed || web !== page) return@start
            showWorkbench(page)
            core.publishNetwork(network.links()) { page.loadUrl(live.origin + "/app/index.html") }
        }, { showStatus("本机核心未能运行\n" + it, true) })
    }

    private fun statusPanel(message: String): Pair<LinearLayout, TextView> {
        val density = resources.displayMetrics.density
        val inset = (20 * density).toInt()
        val cover = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER
            isClickable = true
            setPadding(inset, inset / 2, inset, inset / 2)
            setBackgroundColor(Color.rgb(15, 27, 28))
        }
        val line = TextView(this).apply {
            text = message
            textSize = 16f
            gravity = Gravity.CENTER
            setTextColor(Color.rgb(217, 233, 232))
            setPadding(0, inset, 0, inset)
        }
        cover.addView(TextView(this).apply {
            text = "网脉  NetPulse"
            textSize = 24f
            gravity = Gravity.CENTER
            setTextColor(Color.rgb(192, 235, 109))
        })
        cover.addView(line)
        return cover to line
    }

    // The Android core and the WebView have separate startup times, especially
    // on ARMv7. Keep a native surface until the first React view is mounted.
    private fun showWorkbench(page: WebView) {
        val (cover, line) = statusPanel("正在打开现场工具…")
        bootCover = cover
        setContentView(FrameLayout(this).apply {
            addView(page)
            addView(cover)
        })
        val slow = Runnable {
            if (!closed && bootCover === cover) {
                line.text = "正在加载本机工具，旧设备可能需要更久。\n可以继续等待，长时间没有变化再重试。"
                cover.addView(Button(this).apply {
                    text = "重新打开"
                    setOnClickListener { if (!closed && bootCover === cover) recreate() }
                })
            }
        }
        slowStart = slow
        cover.postDelayed(slow, 20_000)
    }

    private fun hideBootCover() {
        val cover = bootCover ?: return
        slowStart?.let { cover.removeCallbacks(it) }
        slowStart = null
        bootCover = null
        (cover.parent as? FrameLayout)?.removeView(cover)
    }

    override fun onNewIntent(incoming: Intent) {
        super.onNewIntent(incoming)
        if (incoming.action == Intent.ACTION_SEND) {
            setIntent(incoming)
            documents.acceptSharedXml(incoming)
        }
    }

    private fun showStatus(text: String, retry: Boolean, retryLabel: String = "重新启动") {
        if (closed) return
        val panel = statusPanel(text).first
        if (retry) panel.addView(Button(this).apply { this.text = retryLabel; setOnClickListener { recreate() } })
        setContentView(panel)
    }

    private fun script(js: String) = runOnUiThread { if (!closed && core.connection != null) web?.evaluateJavascript(js, null) }
    private fun event(name: String, value: String = "") {
        val arg = JSONObject.quote(value).replace("\u2028", "\\u2028").replace("\u2029", "\\u2029")
        script("window.dispatchEvent(new CustomEvent('$name',{detail:$arg}))")
    }

    private fun say(text: String) {
        if (speech == null) {
            speech = TextToSpeech(this) { status ->
                if (!closed && status == TextToSpeech.SUCCESS) {
                    val lang = speech?.setLanguage(Locale.SIMPLIFIED_CHINESE) ?: TextToSpeech.LANG_MISSING_DATA
                    speechReady = lang >= 0
                    if (speechReady) say(text) else event("netpulse-error", "设备缺少中文语音包，蜂鸣寻线仍可使用")
                } else if (!closed) event("netpulse-error", "设备没有可用的语音引擎")
            }
        } else if (speechReady) speech?.speak(text.take(160), TextToSpeech.QUEUE_FLUSH, null, "netpulse-line")
    }

    private fun localPage(): Boolean = !closed && core.connection?.let { web?.url?.substringBefore('#') == it.origin + "/app/index.html" } == true

    private inner class Bridge {
        @JavascriptInterface fun workbenchReady() = runOnUiThread {
            if (localPage()) hideBootCover()
        }

        @JavascriptInterface fun openDropURL(url: String) = runOnUiThread {
            if (!localPage()) return@runOnUiThread
            val uri = runCatching { java.net.URI(url) }.getOrNull()
            if (uri?.scheme?.lowercase(Locale.ROOT) !in setOf("http", "https") || uri?.host.isNullOrEmpty() ||
                uri?.rawUserInfo != null) {
                event("netpulse-error", "仅支持打开有效的 HTTP 或 HTTPS 链接")
                return@runOnUiThread
            }
            runCatching { startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url)).addCategory(Intent.CATEGORY_BROWSABLE)) }
                .onFailure { event("netpulse-error", "系统没有可用的网页浏览器") }
        }
        @JavascriptInterface fun pickDropFile() = runOnUiThread { if (localPage()) drops.pick() }
        @JavascriptInterface fun dropAction(id: String, name: String, action: String) = runOnUiThread {
            if (localPage()) drops.action(id, name, action)
        }
        @JavascriptInterface fun refreshBackgroundTasks() = runOnUiThread { if (localPage()) TaskRuntime.refresh() }

        @JavascriptInterface fun getLegacyPlaybooks() = if (closed) "[]" else legacyPlaybooks.get()
        @JavascriptInterface fun getLegacyPlaybookStatus() = if (closed) "" else legacyPlaybooks.status()
        @JavascriptInterface fun ackLegacyPlaybooks() = !closed && legacyPlaybooks.acknowledge()

        private fun native(token: String, action: () -> JSONObject): String {
            val c = core.connection
            if (closed || c == null || token != c.token)
                return JSONObject().put("error", "本机会话已过期，请重新打开应用").toString()
            return try { action().toString() }
            catch (e: IllegalArgumentException) { JSONObject().put("error", e.message ?: "参数无效").toString() }
            catch (e: IllegalStateException) { JSONObject().put("error", e.message ?: "操作失败").toString() }
            catch (_: Exception) { JSONObject().put("error", "本机设备或安全存储不可用").toString() }
        }
        private fun ok() = JSONObject().put("ok", true)

        @JavascriptInterface fun serialList(token: String) = native(token) { serial.list() }
        @JavascriptInterface fun serialOpen(token: String, id: String, baud: Int) = native(token) { serial.open(id, baud); ok() }
        @JavascriptInterface fun serialPoll(token: String) = native(token) { serial.poll() }
        @JavascriptInterface fun serialWrite(token: String, line: String, ticket: String) =
            native(token) { serial.write(checkNotNull(core.connection), line, ticket) }
        @JavascriptInterface fun serialClose(token: String) = native(token) { serial.disconnect(); ok() }
        @JavascriptInterface fun credentialSave(token: String, key: String, password: String) =
            native(token) { vault.save(key, password); ok() }
        @JavascriptInterface fun credentialLoad(token: String, key: String) =
            native(token) { JSONObject().put("value", vault.load(key)) }
        @JavascriptInterface fun credentialDelete(token: String, key: String) = native(token) { vault.delete(key); ok() }
        @JavascriptInterface fun readManagedSecret(kind: String, scope: String): String =
            if (closed || core.connection == null) "" else runCatching { vault.load(vault.managedId(kind, scope)) }.getOrDefault("")

        @JavascriptInterface fun writeManagedSecret(kind: String, scope: String, value: String): Boolean =
            !closed && core.connection != null && runCatching {
                val id = vault.managedId(kind, scope)
                if (value.isEmpty()) vault.delete(id) else vault.save(id, value)
            }.isSuccess

        @JavascriptInterface fun saveFieldDocument(kind: String, data: String, share: Boolean) {
            if (!closed && core.connection != null) documents.fieldReport(kind, data, share)
        }

        @JavascriptInterface fun setRunningJobs(jobs: String) = runOnUiThread {
            if (!closed) {
                runningJobs = TaskRuntime.describe(jobs.split(",").filter { it.isNotBlank() }.toSet())
                if (runningJobs.isNotEmpty() && !notificationAsked && android.os.Build.VERSION.SDK_INT >= 33 &&
                    checkSelfPermission(android.Manifest.permission.POST_NOTIFICATIONS) != android.content.pm.PackageManager.PERMISSION_GRANTED &&
                    !prefs.getBoolean("notificationAsked", false) && hasWindowFocus()) {
                    notificationAsked = true
                    prefs.edit().putBoolean("notificationAsked", true).apply()
                    requestPermissions(arrayOf(android.Manifest.permission.POST_NOTIFICATIONS), 88)
                }
                TaskRuntime.refresh()
                title = if (runningJobs.isEmpty()) "NetPulse Mobile" else "NetPulse · " + runningJobs
            }
        }

        @JavascriptInterface fun pickShareFile() = runOnUiThread {
            if (!closed && core.connection != null) documents.pick(DocumentTransfer.SHARE_FILE)
        }

        @JavascriptInterface fun exportPng(base64: String, filename: String): String {
            if (closed || core.connection == null) return JSONObject().put("error", "本机会话已过期").toString()
            return try { documents.exportPng(base64, filename); ok().toString() }
            catch (_: IllegalArgumentException) { JSONObject().put("error", "PNG 无效或超过 16 MiB").toString() }
        }

        @JavascriptInterface fun openRemote(url: String, pin: String) = runOnUiThread {
            val live = core.connection ?: return@runOnUiThread
            if (!closed) RemoteActivity.launch(this@MainActivity, live.origin, live.token, url, pin)
        }
        @JavascriptInterface fun capturePhoto() = runOnUiThread { if (!closed) fieldMedia.pick("camera") }
        @JavascriptInterface fun pickPhoto() = runOnUiThread { if (!closed) fieldMedia.pick("photo") }
        @JavascriptInterface fun scanPairQr() = runOnUiThread {
            if (!closed) runCatching { pairingCamera.launch(null) }.onFailure {
                event("netpulse-qr-image", JSONObject().put("error", "系统相机不可用，请从图片识别或手动配对").toString())
            }
        }
        @JavascriptInterface fun pickQrImage() = runOnUiThread {
            if (!closed) runCatching { qrPicker.launch("image/*") }.onFailure {
                event("netpulse-qr-image", JSONObject().put("error", "系统文件选择器不可用").toString())
            }
        }
        @JavascriptInterface fun saveHandoverImage(png: String) = runOnUiThread {
            if (!closed && core.connection != null) qrMedia.save(png, handover = true)
        }
        @JavascriptInterface fun saveCameraImage(jpeg: String) = runOnUiThread { if (!closed && core.connection != null) qrMedia.save(jpeg, camera = true) }
        @JavascriptInterface fun saveQrImage(png: String) = runOnUiThread { if (!closed) qrMedia.save(png) }
        @JavascriptInterface fun openCameraHelp(vendor: String) = runOnUiThread {
            val url = when(vendor) {
                "hikvision" -> "https://www.hikvision.com/cn/password-reset/"
                "dahua" -> "https://dahuawiki.com/FAQ/Password_Reset_IPC_ConfigTool"
                "tplink" -> "https://security.tp-link.com.cn/service/detail_article_3936.html"
                "vigi" -> "https://www.tp-link.com/ca/support/faq/2870/"
                "tapo" -> "https://www.tp-link.com/uk/support/faq/2790/"
                "mercury" -> "https://service.mercurycom.com.cn/article-1578.html"
                "uniview" -> "https://www.uniview.com/res/202504/30/20250430_1958213_How%20to%20Retrieve%20a%20Uniview%20Camera%27s%20Password_974041_168459_0.pdf"
                "xiongmai" -> "https://www.xiongmaitech.com/about/contact/3"
                else -> return@runOnUiThread
            }
            if (!closed) runCatching { startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url))) }
                .onFailure { event("netpulse-error", "设备上没有可用的网页浏览器") }
        }
        @JavascriptInterface fun pickDxf() = runOnUiThread { if (!closed) fieldMedia.pick("dxf") }
        @JavascriptInterface fun resumeFieldPick() = runOnUiThread { if (!closed) fieldMedia.listen(true) }
        @JavascriptInterface fun pauseFieldPick() = runOnUiThread { if (!closed) fieldMedia.listen(false) }
        @JavascriptInterface fun finishFieldPick(id: String, epoch: Int, ok: Boolean) =
            runOnUiThread { if (!closed) fieldMedia.finish(id, epoch, ok) }
        @JavascriptInterface fun getConnection() = core.connection?.json() ?: "{}"
        @JavascriptInterface fun getWifi() = network.snapshot()
        @JavascriptInterface fun getNetwork() = network.links()
        @JavascriptInterface fun requestWifiPermission() = runOnUiThread { if (!closed) network.requestPermission() }
        @JavascriptInterface fun scanWifi() = runOnUiThread { if (!closed) network.scan() }
        @JavascriptInterface fun setDropDiscovery(active: Boolean) = runOnUiThread {
            if (localPage()) network.setDropDiscovery(active)
        }
        @JavascriptInterface fun enableDiscovery() { if (!closed) network.enableDiscovery() }
        @JavascriptInterface fun openWifiSettings() = runOnUiThread {
            if (!closed) runCatching { startActivity(Intent(Settings.ACTION_WIFI_SETTINGS)) }
                .onFailure { event("netpulse-error", "请从系统设置打开 Wi-Fi") }
        }
        @JavascriptInterface fun openLocationSettings() = runOnUiThread {
            if (!closed) runCatching { startActivity(Intent(Settings.ACTION_LOCATION_SOURCE_SETTINGS)) }
                .onFailure { event("netpulse-error", "请从系统设置开启定位") }
        }
        @JavascriptInterface fun copyText(value: String) = runOnUiThread {
            if (!closed) getSystemService(ClipboardManager::class.java)
                .setPrimaryClip(ClipData.newPlainText("现场简报", value.take(32768)))
        }
        @JavascriptInterface fun sharedRecoveryXml(token: String) = native(token) { documents.sharedXml() }
        @JavascriptInterface fun dismissSharedXml(token: String, id: String) = native(token) { documents.dismissXml(id); ok() }
        @JavascriptInterface fun pickRecoveryXml() = runOnUiThread { if (!closed && core.connection != null) documents.pick(DocumentTransfer.RECOVERY_XML) }
        @JavascriptInterface fun shareRecoveryXml(encoded: String, name: String) {
            if (!closed && core.connection != null) documents.fieldReport("recovery-xml", encoded, true, name)
        }
        @JavascriptInterface fun saveRecoveryFile(kind: String, encoded: String, name: String) {
            if (!closed && core.connection != null && kind in setOf("recovery-xml", "recovery-png", "recovery-jpeg", "recovery-zip")) {
                documents.fieldReport(kind, encoded, false, name)
            }
        }
        @JavascriptInterface fun exportHikvision400(challenge: String, serial: String, share: Boolean) {
            if (!closed && core.connection != null) {
                documents.hikvision400(challenge, serial, share)
            }
        }
        @JavascriptInterface fun pickRectifications() = runOnUiThread { if (!closed && localPage()) documents.pick(DocumentTransfer.ISSUES) }
        @JavascriptInterface fun pickPlatformSheet() = runOnUiThread { if (!closed && localPage()) documents.pick(DocumentTransfer.PLATFORM) }
        @JavascriptInterface fun pickLinkDocument() = runOnUiThread { if (!closed) documents.pick(DocumentTransfer.LINK_PICK) }
        @JavascriptInterface fun importResume() = runOnUiThread { if (!closed) documents.pick(DocumentTransfer.RESUME_IMPORT) }
        @JavascriptInterface fun exportResume(json: String) = runOnUiThread { if (!closed) documents.pick(DocumentTransfer.RESUME_EXPORT, json) }
        @JavascriptInterface fun importPlaybook() = runOnUiThread { if (!closed) documents.pick(DocumentTransfer.PLAYBOOK_IMPORT) }
        @JavascriptInterface fun exportPlaybook(json: String) = runOnUiThread { if (!closed) documents.pick(DocumentTransfer.PLAYBOOK_EXPORT, json) }
        @JavascriptInterface fun sharePlaybook(json: String) {
            if (!closed && json.length <= 128 * 1024)
                documents.fieldReport("playbook", android.util.Base64.encodeToString(json.toByteArray(Charsets.UTF_8), android.util.Base64.NO_WRAP), true)
        }
        @JavascriptInterface fun importSite() = runOnUiThread { if (!closed) documents.pick(DocumentTransfer.IMPORT) }
        @JavascriptInterface fun exportCurrentSite() = runOnUiThread { if (!closed) documents.pick(DocumentTransfer.EXPORT) }
        @JavascriptInterface fun exportSite(json: String) = runOnUiThread { if (!closed) documents.pick(DocumentTransfer.EXPORT, json) }
        @JavascriptInterface fun openSor() = runOnUiThread { if (!closed) documents.pick(DocumentTransfer.SOR) }
        @JavascriptInterface fun speak(text: String) = runOnUiThread { if (!closed) say(text) }
        @JavascriptInterface fun stopSpeech() = runOnUiThread { speech?.stop() }
        @JavascriptInterface fun getPreference(key: String): String =
            if (key == "ai-service") runCatching { vault.load("settings/ai-service") }.getOrDefault("")
            else if (key == "theme" || key == "mask" || key == "openSourceNotice" || diagnosticKey(key) || WallPreferences.isKey(key)) prefs.getString(key, "") ?: "" else ""
        private fun diagnosticKey(key: String) = key.startsWith("diag.") && key.length in 6..512
        @JavascriptInterface fun setPreference(key: String, value: String): Boolean {
            if (key == "ai-service") return runCatching {
                val json = JSONObject(value)
                require(json.length() == 2 && json.getString("model").length in 1..160)
                require(json.getString("baseUrl").length in 1..1024)
                vault.save("settings/ai-service", value)
            }.isSuccess
            if (key == "theme" || key == "mask") {
                prefs.edit().putString(key, value.take(16)).apply()
                return true
            }
            if (key == "openSourceNotice") {
                if (value != "seen") return false
                prefs.edit().putString(key, value).apply()
                return true
            }
            if (diagnosticKey(key)) {
                if (value.length > 48000) return false
                prefs.edit().putString(key, value).apply()
                return true
            }
            if (!WallPreferences.isKey(key) || !WallPreferences.valid(value)) return false
            return prefs.edit().putString(key, value).commit()
        }
    }

    private inner class LocalPages : WebViewClient() {
        private fun local(uri: Uri): Boolean {
            val c = core.connection ?: return false
            return uri.scheme == "http" && uri.encodedAuthority == "127.0.0.1:${c.port}"
        }
        private fun deny() = WebResourceResponse("text/plain", "utf-8", 403, "Forbidden",
            mapOf("Cache-Control" to "no-store"), ByteArray(0).inputStream())

        // The bridge is visible to all frames, so allow only our packaged top-level document.
        override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest) = true
        @Deprecated("For older WebView providers")
        override fun shouldOverrideUrlLoading(view: WebView, url: String) = true

        override fun shouldInterceptRequest(view: WebView, request: WebResourceRequest): WebResourceResponse? {
            val u = request.url
            if (!local(u)) return deny()
            val path = u.path ?: return deny()
            if (request.isForMainFrame && path != "/app/index.html") return deny()
            if (path.startsWith("/api/") && !request.isForMainFrame) return null
            if (request.method != "GET") return deny()
            if (path.startsWith("/_field/")) return fieldMedia.serve(path) ?: deny()
            if (path.startsWith("/_picked/")) return documents.consume(path) ?: deny()
            if (!path.startsWith("/app/")) return deny()
            val resource = path.removePrefix("/app/")
            if (!Regex("[A-Za-z0-9_./-]+").matches(resource) ||
                resource.split('/').any { it.isBlank() || it == "." || it == ".." }) return deny()
            val mime = when (resource.substringAfterLast('.')) {
                "html" -> if (request.isForMainFrame && resource == "index.html") "text/html" else return deny()
                "css" -> "text/css"
                "js" -> "application/javascript"
                "svg" -> "image/svg+xml"
                "png" -> "image/png"
                "woff2" -> "font/woff2"
                else -> "application/octet-stream"
            }
            val csp = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
                "media-src 'self' blob:; img-src 'self' data: blob:; font-src 'self'; connect-src 'self'; frame-src 'none'; " +
                "object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
            return try {
                WebResourceResponse(mime, "utf-8", 200, "OK", mapOf("Content-Security-Policy" to csp,
                    "X-Content-Type-Options" to "nosniff", "Cache-Control" to "no-store"),
                    assets.open("www/$resource"))
            } catch (_: java.io.IOException) { deny() }
        }
    }

    override fun onResume() { super.onResume(); web?.let { it.onResume(); network.resume() } }
    override fun onUserLeaveHint() {
        super.onUserLeaveHint()
        if (runningJobs.isNotEmpty()) android.widget.Toast.makeText(this,
            runningJobs + "运行中，可在顶部任务条查看。", android.widget.Toast.LENGTH_SHORT).show()
    }
    override fun onPause() { TaskRuntime.refresh(); network.pause(); speech?.stop(); web?.onPause(); super.onPause() }
    override fun onRequestPermissionsResult(code: Int, permissions: Array<String>, results: IntArray) {
        super.onRequestPermissionsResult(code, permissions, results)
        if (code == 42) event("netpulse-wifi")
        if (code == QrMedia.PermissionCode) qrMedia.permission(results.firstOrNull() == android.content.pm.PackageManager.PERMISSION_GRANTED)
    }
    @Deprecated("System document picker")
    override fun onActivityResult(code: Int, result: Int, data: Intent?) {
        super.onActivityResult(code, result, data)
        val selection = data.takeIf { result == RESULT_OK }
        if (drops.result(code, selection)) return
        val clip = if (code == DocumentTransfer.PLAYBOOK_IMPORT) selection?.clipData else null
        documents.result(code, selection?.data ?: clip?.takeIf { it.itemCount > 0 }?.getItemAt(0)?.uri, clip)
    }
    override fun onSaveInstanceState(outState: Bundle) {
        super.onSaveInstanceState(outState)
        outState.putBoolean("shareDismissed", documents.shareDismissed)
        fieldMedia.save(outState)
        drops.save(outState)
    }
    override fun onDestroy() {
        closed = true
        hideBootCover()
        legacyPlaybooks.close()
        TaskRuntime.detach(this)
        drops.close()
        network.pause()
        documents.close()
        fieldMedia.close(!isFinishing)
        qrMedia.close()
        serial.destroy()
        speech?.stop()
        speech?.shutdown()
        web?.let { page ->
            page.removeJavascriptInterface("NetPulseNative")
            (page.parent as? android.view.ViewGroup)?.removeView(page)
            page.destroy()
        }
        web = null
        super.onDestroy()
    }
}
