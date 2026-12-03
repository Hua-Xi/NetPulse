package org.netpulse.mobile

import java.io.File
import java.io.InputStream
import java.io.OutputStream

internal object DropFiles {
    const val limit = 1024L * 1024 * 1024
    enum class InstallStep { SETTINGS, SYSTEM_INSTALLER, DENIED }
    fun installationStep(api: Int, allowed: Boolean, returnedFromSettings: Boolean): InstallStep = when {
        api < 26 || allowed -> InstallStep.SYSTEM_INSTALLER
        returnedFromSettings -> InstallStep.DENIED
        else -> InstallStep.SETTINGS
    }

    private val idPattern = Regex("[0-9a-f]{32}")
    fun resolve(root: File, id: String, name: String): File {
        require(idPattern.matches(id)) { "快传记录编号无效" }
        require(name.isNotBlank() && name != "." && name != ".." && name.toByteArray(Charsets.UTF_8).size <= 255 &&
            name.none { it == '/' || it == '\\' || it.isISOControl() }) { "快传文件名无效" }
        val expected = File(File(root.canonicalFile, id), name)
        require(expected.canonicalFile == expected) { "快传路径无效" }
        return expected
    }

    fun copy(input: InputStream, output: OutputStream, maximum: Long = limit): Long {
        val buf = ByteArray(64 * 1024)
        var total = 0L
        while (true) {
            if (Thread.currentThread().isInterrupted) throw InterruptedException()
            val n = input.read(buf)
            if (n < 0) return total
            total += n
            require(total <= maximum) { "文件超过本次快传大小上限" }
            output.write(buf, 0, n)
        }
    }
}
