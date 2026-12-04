package org.netpulse.mobile

import android.app.Activity
import android.database.sqlite.SQLiteDatabase
import android.os.Handler
import android.os.Looper
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebStorage
import android.webkit.WebView
import android.webkit.WebViewClient
import org.json.JSONArray
import org.json.JSONObject
import org.json.JSONTokener
import java.io.ByteArrayOutputStream
import java.io.File
import java.security.MessageDigest
import java.util.concurrent.Executors

/** Reads the one public playbook key written by versions using a different localhost port each launch. */
internal class LegacyPlaybooks(private val activity: Activity, private val ready: () -> Unit) {
    companion object {
        private const val KEY = "netpulse.branch-trees"
        private const val MAX_CHARS = 3 * 1024 * 1024
        private val originPattern = Regex("""http://127\.0\.0\.1:([1-9][0-9]{0,4})/?""")
        private val sqliteName = Regex("""http_127\.0\.0\.1_([1-9][0-9]{0,4})\.localstorage""")
        private val databaseOrigin = Regex("""(?:META(?:ACCESS)?:|_)http://127\.0\.0\.1:([1-9][0-9]{0,4})(?![0-9])""")
        internal fun origin(value: String): String? {
            val port = originPattern.matchEntire(value)?.groupValues?.get(1)?.toIntOrNull() ?: return null
            return if (port in 1..65535) "http://127.0.0.1:$port" else null
        }
        internal fun fingerprint(data: String): String = MessageDigest.getInstance("SHA-256")
            .digest(data.toByteArray(Charsets.UTF_8)).joinToString("") { "%02x".format(it) }
        internal fun legacyObjects(raw: String): List<JSONObject> {
            require(raw.length <= MAX_CHARS)
            val tok = JSONTokener(raw)
            val list = tok.nextValue() as? JSONArray ?: throw IllegalArgumentException("invalid library")
            require(tok.nextClean() == '\u0000' && list.length() <= 4096)
            return (0 until list.length()).map { list.getJSONObject(it) }
        }
        internal fun readIndexOrigins(file: File, cap: Long, add: (String) -> Unit): Long {
            var read = 0L
            file.inputStream().buffered().use { input ->
                val chunk = ByteArray(32768)
                var carry = ""
                while (read < cap) {
                    val n = input.read(chunk, 0, minOf(chunk.size.toLong(), cap - read).toInt())
                    if (n < 0) break
                    read += n
                    val part = carry + String(chunk, 0, n, Charsets.ISO_8859_1)
                    // A port spanning two chunks must be matched only after its delimiter is present.
                    val limit = if (read < file.length()) part.length - 1 else part.length
                    for (match in databaseOrigin.findAll(part)) {
                        val end = match.range.last + 1
                        if (end > limit || end < part.length && part[end] != '\u0000' &&
                            part[end] != '/' && part[end].code >= 32) continue
                        origin("http://127.0.0.1:" + match.groupValues[1])?.let(add)
                    }
                    carry = part.takeLast(64)
                }
            }
            return read
        }
    }

    private val main = Handler(Looper.getMainLooper())
    private val worker = Executors.newSingleThreadExecutor()
    private val prefs = activity.getSharedPreferences("legacy-playbook-import-v126", Activity.MODE_PRIVATE)
    private val docs = linkedMapOf<String, JSONObject>()
    private var characters = 0
    // Track unresolved reads only after finding a nonempty playbook key.
    private val missingOrigins = mutableSetOf<String>()
    private var reader: WebView? = null
    @Volatile private var closed = false
    private var started = false
    private var payload = "[]"
    private var delivered: Set<String> = emptySet()
    private var pending: Set<String> = emptySet()
    private var status = ""
    private val accepted = prefs.getStringSet("items", emptySet()).orEmpty().toMutableSet()

    @Synchronized fun get(): String {
        if (!closed && !started) {
            started = true
            main.post { if (!closed) discover() }
        }
        delivered = pending
        return payload
    }
    @Synchronized fun status(): String = status
    @Synchronized fun acknowledge(): Boolean {
        if (closed || delivered.isEmpty() || delivered != pending) return false
        val next = accepted + delivered
        if (!prefs.edit().putStringSet("items", next).commit()) {
            status = "迁移记录尚未保存，请重新打开排障树核对。"
            return false
        }
        accepted.addAll(delivered)
        pending = emptySet()
        delivered = emptySet()
        payload = "[]"
        docs.clear()
        return true
    }

    private fun discover() {
        // WebStorage only lists quota-managed origins on some providers. Also check the private profile.
        var launched = false
        fun launch(origins: Set<String>) {
            if (launched || closed) return
            launched = true
            worker.execute {
                val ports = origins.toMutableSet()
                runCatching { readProfiles(ports) }
                main.post { if (!closed) readOrigins(ports.toList()) }
            }
        }
        main.postDelayed({ launch(emptySet()) }, 1500)
        try {
            WebStorage.getInstance().getOrigins { all ->
                val origins = all?.keys.orEmpty().mapNotNull { (it as? String)?.let(::origin) }.toSet()
                launch(origins)
            }
        } catch (_: RuntimeException) { launch(emptySet()) }
    }

    private fun readProfiles(ports: MutableSet<String>) {
        val root = File(activity.applicationInfo.dataDir, "app_webview")
        if (!root.isDirectory) return
        val base = root.canonicalPath + File.separator
        val profiles = listOf(root, File(root,"Default"))
        for (profile in profiles) {
            if (closed || !profile.isDirectory || (profile!=root && !profile.canonicalPath.startsWith(base))) continue
            val history = File(profile, "History")
            if (history.isFile && history.canonicalPath.startsWith(base)) runCatching {
                openReadOnly(history).use { db ->
                    db.rawQuery("SELECT DISTINCT url FROM urls WHERE url LIKE ? LIMIT 4097",
                        arrayOf("http://127.0.0.1:%/app/index.html%")).use { cursor ->
                        while (cursor.moveToNext()) {
                            val address = cursor.getString(0)
                            val baseURL = address.substringBefore('#').substringBefore('?')
                            if (baseURL.endsWith("/app/index.html")) origin(baseURL.removeSuffix("/app/index.html"))?.let { ports.add(it) }
                        }
                    }
                }
            }
            val local = File(profile, "Local Storage")
            if (!local.isDirectory || !local.canonicalPath.startsWith(base)) continue
            for (f in local.listFiles().orEmpty()) {
                if (closed) return
                val port = sqliteName.matchEntire(f.name)?.groupValues?.get(1) ?: continue
                val addr = origin("http://127.0.0.1:$port") ?: continue
                if (!f.isFile || !f.canonicalPath.startsWith(base)) continue
                ports.add(addr)
                runCatching {
                    openReadOnly(f).use { db ->
                        val raw = readSQLiteValue(db) { missingOrigins.add(addr) }
                        if (!raw.isNullOrEmpty()) collectFrom(addr, raw)
                    }
                }
            }
            val level = File(local,"leveldb")
            var budget = 64L*1024*1024
            if (level.isDirectory && level.canonicalPath.startsWith(base)) {
                for (f in level.listFiles().orEmpty().sortedByDescending { it.lastModified() }) {
                    if (closed) return
                    if (!(f.extension in setOf("log","ldb","sst")) || !f.isFile || !f.canonicalPath.startsWith(base)) continue
                    if (budget <= 0) break
                    runCatching {
                        val used = if(f.extension=="log") readIndexOrigins(f,budget) { ports.add(it) } else LegacyOriginIndex.origins(f,budget) { ports.add(it) }
                        budget-=used
                    }
                }
            }
        }
    }
    private fun openReadOnly(f: File) = SQLiteDatabase.openDatabase(f.path, null,
        SQLiteDatabase.OPEN_READONLY or SQLiteDatabase.NO_LOCALIZED_COLLATORS)

    private fun readSQLiteValue(db: SQLiteDatabase, found: () -> Unit):String? {
        // A single BLOB can exceed the Android 6 CursorWindow even when it fits localStorage.
        val (blob,size) = db.rawQuery("SELECT typeof(value),length(value) FROM ItemTable WHERE key=?", arrayOf(KEY)).use {
            if(!it.moveToFirst()) return null
            val blob=it.getString(0)=="blob"
            val length=it.getLong(1)
            if (length > 0) found()
            require(length in 0L..(if(blob) MAX_CHARS*2L else MAX_CHARS.toLong()))
            Pair(blob,length.toInt())
        }
        val bytes=ByteArrayOutputStream()
        val text=StringBuilder()
        var at=0
        while(at<size) {
            val take=minOf(32768,size-at)
            db.rawQuery("SELECT substr(value,?,?) FROM ItemTable WHERE key=?",arrayOf((at+1).toString(),take.toString(),KEY)).use {
                require(it.moveToFirst())
                if(blob) {
                    val part=it.getBlob(0)
                    require(part.size==take)
                    bytes.write(part)
                } else text.append(it.getString(0))
            }
            at+=take
        }
        if (!blob) return text.toString()
        val raw=bytes.toByteArray()
        val cs = when {
            raw.size>=2 && raw[1].toInt()==0 -> Charsets.UTF_16LE
            raw.size>=2 && raw[0].toInt()==0 -> Charsets.UTF_16BE
            else -> Charsets.UTF_8
        }
        return String(raw,cs)
    }

    private fun collectFrom(origin: String, raw: String) {
        missingOrigins.add(origin)
        collect(raw)
        missingOrigins.remove(origin)
    }

    private fun collect(raw: String) {
        for (tree in legacyObjects(raw)) {
            val text = tree.toString()
            val id = fingerprint(text)
            if (accepted.contains(id) || docs.containsKey(id)) continue
            require(characters.toLong() + text.length <= 5L*1024*1024)
            docs[id] = tree
            characters += text.length
        }
    }

    private fun readOrigins(origins: List<String>) {
        if (origins.isEmpty()) { finish(); return }
        val view = SystemWebView.create(activity) ?: run { finish(); return }
        reader = view
        with(view.settings) {
            javaScriptEnabled=true
            domStorageEnabled=true
            allowFileAccess=false
            allowContentAccess=false
            blockNetworkLoads=true
            javaScriptCanOpenWindowsAutomatically=false
            setSupportMultipleWindows(false)
        }
        // No application interface is added to this WebView. Every load uses a fixed local document.
        var next = 0
        var ticket = 0
        var expected = ""
        fun process() {
            if (closed) return
            if (next>=origins.size) { finish(); return }
            expected=origins[next++]+"/__playbook_migration__"
            val id=++ticket
            main.postDelayed({
                if (!closed && reader===view && id==ticket) {
                    ticket++
                    view.stopLoading()
                    process()
                }
            },2500)
            val html="<html><head><meta http-equiv='Content-Security-Policy' content=\"default-src 'none'; object-src 'none'; frame-src 'none'\"></head><body></body></html>"
            view.loadDataWithBaseURL(expected,html,"text/html","UTF-8",expected)
        }
        view.webViewClient=object:WebViewClient(){
            private fun deny()=WebResourceResponse("text/plain","UTF-8",403,"Forbidden",emptyMap(),ByteArray(0).inputStream())
            override fun shouldInterceptRequest(v:WebView,req:WebResourceRequest)=deny()
            @Deprecated("Older provider") override fun shouldInterceptRequest(v:WebView,url:String)=deny()
            override fun shouldOverrideUrlLoading(v:WebView,req:WebResourceRequest)=true
            @Deprecated("Older provider") override fun shouldOverrideUrlLoading(v:WebView,url:String)=true
            override fun onPageFinished(v:WebView,url:String) {
                if (closed || reader!==view || url!=expected || view.url!=expected) return
                val id=ticket
                val source=expected.substringBefore("/__playbook_migration__")
                val expectedOrigin=JSONObject.quote(source)
                val js="(function(){if(location.origin!=="+expectedOrigin+")return null;try{var s=localStorage.getItem('netpulse.branch-trees');return s===null?'':s.length<="+MAX_CHARS+"?s:'[oversize]';}catch(e){return null;}})()"
                view.evaluateJavascript(js) { encoded ->
                    if (id!=ticket || closed || reader!==view) return@evaluateJavascript
                    ticket++
                    worker.execute {
                        runCatching {
                            val raw = JSONTokener(encoded ?: "null").nextValue() as? String
                            if (!raw.isNullOrEmpty()) collectFrom(source, raw)
                        }
                        main.post { if (!closed) process() }
                    }
                }
            }
        }
        process()
    }

    private fun finish() {
        reader?.destroy()
        reader=null
        synchronized(this) {
            payload=JSONArray(docs.values.toList()).toString()
            pending=docs.keys.toSet()
            if (missingOrigins.isNotEmpty()) status="部分旧剧本来源未能完整读取。可重新打开应用重试，原资料仍保存在本机。"
        }
        if (!closed) ready()
    }
    fun close() {
        closed=true
        main.removeCallbacksAndMessages(null)
        reader?.destroy()
        reader=null
        worker.shutdownNow()
    }
}
