package org.netpulse.mobile

import android.content.Context
import android.webkit.WebView

internal object SystemWebView {
    const val guidance = "系统 WebView 无法启动。请在系统设置的应用列表启用或更新 Android System WebView。" +
        "如果设备使用 Chrome 提供 WebView，请启用或更新 Chrome。缺少组件时请从系统应用商店安装，然后返回重试。"

    fun create(context: Context): WebView? = try {
        WebView(context)
    } catch (e: RuntimeException) {
        val providerFailure = generateSequence<Throwable>(e) { it.cause }.take(12).any { cause ->
            cause.javaClass.name.contains("MissingWebViewPackageException") ||
                cause.stackTrace.any { it.className == "android.webkit.WebViewFactory" }
        }
        if (!providerFailure) throw e
        null
    } catch (_: LinkageError) {
        // The selected provider can be present but missing its compatible classes or native library.
        null
    }
}
