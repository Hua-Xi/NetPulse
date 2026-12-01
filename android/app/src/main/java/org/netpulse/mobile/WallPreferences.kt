package org.netpulse.mobile

import org.json.JSONObject
import java.net.URI

/** Public wall layout only. Authentication, images and diagnostic text stay out of preferences. */
internal object WallPreferences {
    fun isKey(key: String) = key.startsWith("cctv-wall:") && key.length in 11..1024 &&
        key.none { it.isISOControl() }

    private fun localHost(host: String): Boolean = runCatching {
        RemotePairing.parse("http://$host/"); true
    }.getOrDefault(false)

    private fun JSONObject.only(vararg names: String) = keys().asSequence().all { it in names }

    fun valid(text: String): Boolean = runCatching {
        require(text.length <= 32768)
        val w = JSONObject(text)
        require(w.only("slots","size","period","running","blocked","filter"))
        require(w.get("size") in listOf(4,9) && w.get("period") in listOf(1,2,3))
        require(w.get("running") is Boolean && w.get("filter") in setOf("all","ONVIF","SADP","DHIP"))
        val slots = w.getJSONArray("slots")
        require(slots.length() <= 9)
        for (i in 0 until slots.length()) {
            val s = slots.getJSONObject(i)
            require(s.only("id","position","url","vendor","channel","requiresCredentials"))
            require(s.get("id") is Number && s.getLong("id") > 0 &&
                s.get("position") in (0..8).toList() && s.get("channel") is Int && s.getInt("channel") in 1..512)
            require(s.get("requiresCredentials") is Boolean && s.get("vendor") in setOf("onvif","hikvision","dahua"))
            val u = URI(s.getString("url"))
            require(u.scheme in setOf("http","https") && u.rawUserInfo == null && u.rawQuery == null &&
                u.rawFragment == null && u.rawPath.isNullOrEmpty() && (u.port == -1 || u.port in 1..65535) &&
                u.host?.let(::localHost) == true)
        }
        val blocks = w.getJSONArray("blocked")
        for (i in 0 until blocks.length()) require(localHost(blocks.getString(i)) &&
            URI("http://" + blocks.getString(i)).host == blocks.getString(i))
        true
    }.getOrDefault(false)
}
