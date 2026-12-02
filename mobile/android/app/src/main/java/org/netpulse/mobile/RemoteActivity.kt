package org.netpulse.mobile

import android.annotation.SuppressLint
import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.text.InputFilter
import android.text.InputType
import android.view.View
import android.view.WindowManager
import android.webkit.CookieManager
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Button
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import androidx.activity.ComponentActivity
import androidx.activity.result.contract.ActivityResultContracts
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.Proxy
import java.net.URL
import java.util.concurrent.Executors

class RemoteActivity : ComponentActivity() {
    private data class Launch(val core: String, val token: String, val url: String, val pin: String)
    private data class Session(val url: String, val key: String, val cookie: String, val bootstrap: String)
    companion object {
        // Android may save activity extras. Launch data travels only within this process.
        private var pending: Launch? = null
        fun launch(context: Context, core: String, token: String, url: String, pin: String) {
            pending = Launch(core, token, url.take(2048), pin.take(6))
            try { context.startActivity(Intent(context, RemoteActivity::class.java)) }
            catch (e: RuntimeException) { pending = null; throw e }
        }
    }
    private lateinit var config: Launch
    private lateinit var urlBox: EditText
    private lateinit var pinBox: EditText
    private lateinit var status: TextView
    private lateinit var connect: Button
    private val worker = Executors.newSingleThreadExecutor()
    private var session: Session? = null
    private var web: WebView? = null
    @Volatile private var destroyed = false

    private val camera = registerForActivityResult(ActivityResultContracts.TakePicturePreview()) { bitmap ->
        if (bitmap != null) decode { bitmap }
    }
    private val gallery = registerForActivityResult(ActivityResultContracts.GetContent()) { uri ->
        if (uri != null && uri.scheme == "content") decode { image(uri) }
    }

    private fun dp(v: Int) = (v * resources.displayMetrics.density + .5f).toInt()
    private fun button(label: String, action: () -> Unit) = Button(this).apply {
        text = label; minHeight = dp(48); setOnClickListener { action() }
    }
    private fun layout() = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL; isSaveEnabled = false }
    private fun label(text: String) = TextView(this).apply { this.text = text; textSize = 16f }

    override fun onCreate(savedInstanceState: Bundle?) {
        if (getSharedPreferences("display", MODE_PRIVATE).getString("theme", "") == "light")
            setTheme(android.R.style.Theme_Material_Light_NoActionBar)
        super.onCreate(savedInstanceState)
        window.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
        config = pending ?: run { finish(); return }
        pending = null
        if (getSharedPreferences("display", MODE_PRIVATE).getString("mask", "") == "true") { finish(); return }
        if (Build.VERSION.SDK_INT >= 26) {
            window.decorView.importantForAutofill = View.IMPORTANT_FOR_AUTOFILL_NO_EXCLUDE_DESCENDANTS
        }
        val panel = layout().apply { setPadding(dp(16),dp(12),dp(16),dp(16)) }
        panel.addView(label("电脑遥控").apply { textSize=22f })
        panel.addView(label("打开电脑版的手机遥控页，让二维码尽量填满相机取景框。"))
        panel.addView(button("拍摄二维码") {
            runCatching { camera.launch(null) }.onFailure { status.text = "无法打开相机，可以选择二维码图片或手动输入。" }
        })
        panel.addView(button("选择二维码图片") {
            runCatching { gallery.launch("image/*") }.onFailure { status.text = "无法打开相册，请手动输入。" }
        })
        panel.addView(label("电脑局域网地址"))
        urlBox = EditText(this).apply {
            isSingleLine = true; isSaveEnabled = false
            inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_URI
            filters = arrayOf(InputFilter.LengthFilter(2048)); setText(config.url)
            hint = "粘贴电脑显示的完整地址"
        }
        panel.addView(urlBox)
        panel.addView(label("六位 PIN"))
        pinBox = EditText(this).apply {
            isSingleLine = true; isSaveEnabled=false
            inputType = InputType.TYPE_CLASS_NUMBER or InputType.TYPE_NUMBER_VARIATION_PASSWORD
            filters = arrayOf(InputFilter.LengthFilter(6)); setText(config.pin)
        }
        panel.addView(pinBox)
        connect = button("连接电脑") { join() }
        panel.addView(connect)
        status = label(""); status.accessibilityLiveRegion = View.ACCESSIBILITY_LIVE_REGION_POLITE
        panel.addView(status)
        panel.addView(button("返回工具与交接") { finish() })
        setContentView(ScrollView(this).apply { addView(panel) })
    }

    private fun decode(getBitmap: () -> Bitmap) {
        if (!connect.isEnabled) return
        connect.isEnabled = false
        status.text = "正在识别二维码…"
        worker.execute {
            val result = runCatching {
                val bitmap = getBitmap()
                try {
                    val pixels = IntArray(bitmap.width * bitmap.height)
                    bitmap.getPixels(pixels,0,bitmap.width,0,0,bitmap.width,bitmap.height)
                    RemotePairing.scan(bitmap.width,bitmap.height,pixels)
                } finally { bitmap.recycle() }
            }
            runOnUiThread {
                if (destroyed) return@runOnUiThread
                connect.isEnabled = true
                result.onSuccess {
                    urlBox.setText(it.url); pinBox.setText(it.pin)
                    status.text = if (it.pin.isEmpty()) "已识别地址，请输入电脑显示的六位 PIN。" else "已识别地址和 PIN，请核对后连接。"
                }.onFailure { status.text = "未识别到有效的局域网配对码。请靠近重拍、选原图或手动输入。" }
            }
        }
    }
    private fun image(uri: Uri): Bitmap {
        val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        contentResolver.openInputStream(uri)?.use { BitmapFactory.decodeStream(it,null,bounds) }
        require(bounds.outWidth in 1..32768 && bounds.outHeight in 1..32768)
        val opts = BitmapFactory.Options().apply {
            inSampleSize = 1
            while (maxOf(bounds.outWidth,bounds.outHeight) / inSampleSize > 1800) inSampleSize *= 2
        }
        return contentResolver.openInputStream(uri)?.use { BitmapFactory.decodeStream(it,null,opts) }
            ?: throw IllegalArgumentException()
    }

    private fun core(action: String,body: JSONObject): JSONObject {
        val c = URL(config.core + "/api/remote/" + action).openConnection(Proxy.NO_PROXY) as HttpURLConnection
        try {
            c.instanceFollowRedirects=false; c.requestMethod="POST"; c.doOutput=true
            c.connectTimeout=3000; c.readTimeout=5000
            c.setRequestProperty("Origin",config.core)
            c.setRequestProperty("X-NetPulse-Token",config.token)
            c.setRequestProperty("Content-Type","application/json")
            c.outputStream.use { it.write(body.toString().toByteArray(Charsets.UTF_8)) }
            check(c.responseCode == 200)
            return c.inputStream.bufferedReader().use { JSONObject(it.readText()) }
        } finally { c.disconnect() }
    }
    private fun end(s: Session) {
        runCatching { core("close",JSONObject().put("key",s.key)) }
    }

    private fun join() {
        val pair = runCatching { RemotePairing.parse(urlBox.text.toString(),pinBox.text.toString()) }
            .getOrElse { status.text=it.message; return }
        if (pair.pin.length != 6) { status.text="请输入电脑显示的六位 PIN。"; return }
        connect.isEnabled=false
        status.text="正在打开遥控页…"
        worker.execute {
            val result = runCatching {
                val obj = core("open",JSONObject().put("url",pair.url))
                Session(obj.getString("url"),obj.getString("key"),obj.getString("cookieName"),obj.getString("bootstrap"))
            }
            runOnUiThread {
                if (destroyed) {
                    result.getOrNull()?.let { s -> kotlin.concurrent.thread { end(s) } }
                    return@runOnUiThread
                }
                result.onSuccess { show(it,pair.pin) }.onFailure {
                    connect.isEnabled=true; status.text="无法创建遥控会话，请检查局域网地址并重新打开工具。"
                }
            }
        }
    }
    @SuppressLint("SetJavaScriptEnabled")
    private fun show(s: Session, pin: String) {
        val origin = Uri.parse(s.url)
        if (origin.scheme != "http" || origin.host != "127.0.0.1" || origin.port !in 1..65535 ||
            origin.userInfo != null || !s.bootstrap.matches(Regex("[a-f0-9]{64}")) || !s.key.matches(Regex("[a-f0-9]{64}")) || s.cookie!="np_remote_${origin.port}") {
            worker.execute { end(s) }; finish(); return
        }
        val page = SystemWebView.create(this) ?: run {
            worker.execute { end(s) }
            connect.isEnabled = true
            status.text = SystemWebView.guidance
            return
        }
        web = page
        session=s
        urlBox.text.clear();pinBox.text.clear()
        val panel=layout()
        val bar=LinearLayout(this).apply { orientation=LinearLayout.HORIZONTAL }
        val notice=label("在电脑页面点选 PIN 输入框，再点「填入 PIN」。")
        var remainingPin=pin
        val fill=button("填入 PIN") {
            val pageUri=page.url?.let(Uri::parse)
            if (remainingPin.length!=6 || pageUri?.scheme!="http" || pageUri.encodedAuthority!=origin.encodedAuthority) return@button
            val value=JSONObject.quote(remainingPin)
            val script="""(function(){var e=document.activeElement;
                if(!(e instanceof HTMLInputElement)||e.disabled||e.readOnly||
                   !/^(text|password|tel|number|search)$/.test(e.type))return false;
                Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set.call(e,$value);
                e.dispatchEvent(new Event('input',{bubbles:true}));e.dispatchEvent(new Event('change',{bubbles:true}));return true;})()"""
            page.evaluateJavascript(script) { ok ->
                notice.text=if(ok=="true") "已填入 PIN，请在电脑页确认连接。" else "请先在电脑页面点选 PIN 输入框。"
                if(ok=="true") remainingPin=""
            }
        }
        bar.addView(button("关闭遥控") { finish() });bar.addView(fill);panel.addView(bar);panel.addView(notice)
        panel.addView(page,LinearLayout.LayoutParams(-1,0,1f));setContentView(panel)
        page.isSaveEnabled=false
        with(page.settings) {
            javaScriptEnabled=true
            allowFileAccess=false;allowContentAccess=false
            domStorageEnabled=false;databaseEnabled=false;saveFormData=false
            javaScriptCanOpenWindowsAutomatically=false;setSupportMultipleWindows(false)
            cacheMode=WebSettings.LOAD_NO_CACHE
            mixedContentMode=WebSettings.MIXED_CONTENT_NEVER_ALLOW
            mediaPlaybackRequiresUserGesture=false
            setGeolocationEnabled(false)
        }
        page.webViewClient=object:WebViewClient(){
            fun local(uri:Uri)=uri.scheme==origin.scheme && uri.encodedAuthority==origin.encodedAuthority
            override fun shouldOverrideUrlLoading(view:WebView,req:WebResourceRequest)=!local(req.url)
            @Deprecated("Older WebView")
            override fun shouldOverrideUrlLoading(view:WebView,url:String)=!local(Uri.parse(url))
            override fun shouldInterceptRequest(view:WebView,req:WebResourceRequest):WebResourceResponse? {
                return if(local(req.url)) null else WebResourceResponse("text/plain","utf-8",403,"Forbidden",
                    mapOf("Cache-Control" to "no-store"),ByteArray(0).inputStream())
            }
        }
        CookieManager.getInstance().setAcceptThirdPartyCookies(page,false)
        // Let WebView accept the proxy's HttpOnly cookie during an HTTP redirect.
        // Some API 24 WebViews omit native setCookie() cookies on the first navigation.
        page.loadUrl("http://127.0.0.1:${origin.port}/_netpulse_remote_start",
            mapOf("X-NetPulse-Bootstrap" to s.bootstrap))

    }

    override fun onDestroy() {
        destroyed=true
        web?.let { page ->
            page.stopLoading();page.clearHistory();page.clearFormData()
            (page.parent as? android.view.ViewGroup)?.removeView(page)
            page.destroy()
        }
        session?.let { s ->
            CookieManager.getInstance().setCookie(s.url,"${s.cookie}=; Path=/; Max-Age=0; HttpOnly",null)
            worker.execute { end(s) }
        }
        worker.shutdown()
        super.onDestroy()
    }
}
