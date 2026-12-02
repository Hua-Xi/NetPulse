package org.netpulse.mobile

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import java.security.KeyStore
import java.security.MessageDigest
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

internal class CredentialVault(context: Context) {
    private val prefs = context.getSharedPreferences("terminal-secrets", Context.MODE_PRIVATE)
    private val alias = "netpulse.terminal.v1"

    fun managedId(kind: String, scope: String): String {
        require(kind in setOf("ai", "snmp", "camera") && scope.isNotBlank()
            && scope.length <= 4096 && scope.none { it.isISOControl() })
        if (kind == "ai") {
            val uri = java.net.URI(scope)
            require(uri.scheme == "https" && uri.host != null && uri.rawUserInfo == null &&
                uri.rawQuery == null && uri.rawFragment == null) { "AI 密钥需要 HTTPS 服务地址" }
        }
        // Keep names bounded even for long site identifiers. Never persist an endpoint in plaintext.
        val digest = MessageDigest.getInstance("SHA-256").digest(scope.toByteArray(Charsets.UTF_8))
        return "managed/$kind/" + Base64.encodeToString(digest, Base64.NO_WRAP or Base64.URL_SAFE)
    }

    private fun slot(id: String): String {
        require(id.length in 1..512 && id.none { it.isISOControl() }) { "凭据名称无效" }
        return Base64.encodeToString(MessageDigest.getInstance("SHA-256").digest(id.toByteArray(Charsets.UTF_8)),
            Base64.NO_WRAP or Base64.URL_SAFE)
    }

    private fun key(create: Boolean): SecretKey {
        val store = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        (store.getKey(alias, null) as? SecretKey)?.let { return it }
        check(create) { "请重新输入凭据" }
        val generator = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore")
        generator.init(KeyGenParameterSpec.Builder(alias, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
            .setBlockModes(KeyProperties.BLOCK_MODE_GCM).setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
            .setKeySize(256).build())
        return generator.generateKey()
    }

    @Synchronized fun save(id: String, value: String) {
        val name = slot(id)
        val bytes = value.toByteArray(Charsets.UTF_8)
        require(bytes.size in 1..8192) { "凭据为空或过长" }
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        try {
            cipher.init(Cipher.ENCRYPT_MODE, key(true))
            cipher.updateAAD(name.toByteArray(Charsets.UTF_8))
            val iv = cipher.iv
            check(iv.size == 12) { "系统密钥库未提供标准 IV" }
            val encrypted = Base64.encodeToString(iv + cipher.doFinal(bytes), Base64.NO_WRAP)
            check(prefs.edit().putString(name, encrypted).commit()) { "保存凭据失败" }
        } finally { bytes.fill(0) }
    }

    @Synchronized fun load(id: String): String {
        val name = slot(id)
        val data = prefs.getString(name, null) ?: return ""
        val combined = Base64.decode(data, Base64.NO_WRAP)
        check(combined.size > 28) { "本机凭据损坏，请重新输入" }
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.DECRYPT_MODE, key(false), GCMParameterSpec(128, combined, 0, 12))
        cipher.updateAAD(name.toByteArray(Charsets.UTF_8))
        val bytes = cipher.doFinal(combined, 12, combined.size - 12)
        return try { String(bytes, Charsets.UTF_8) } finally { bytes.fill(0) }
    }

    @Synchronized fun delete(id: String) {
        check(prefs.edit().remove(slot(id)).commit()) { "删除凭据失败" }
    }
}
