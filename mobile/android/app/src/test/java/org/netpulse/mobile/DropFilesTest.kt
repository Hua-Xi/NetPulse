package org.netpulse.mobile

import org.junit.Assert.*
import org.junit.Test
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.InputStream
import java.io.OutputStream
import java.nio.file.Files

class DropFilesTest {
    @Test fun installSettingsReturnIsRecheckedOnce() {
        assertEquals(DropFiles.InstallStep.SYSTEM_INSTALLER, DropFiles.installationStep(23, false, false))
        assertEquals(DropFiles.InstallStep.SETTINGS, DropFiles.installationStep(26, false, false))
        assertEquals(DropFiles.InstallStep.DENIED, DropFiles.installationStep(34, false, true))
        assertEquals(DropFiles.InstallStep.SYSTEM_INSTALLER, DropFiles.installationStep(34, true, true))
    }

    @Test fun verifiesInboxPaths() {
        val root = Files.createTempDirectory("inbox").toFile()
        val id = "0123456789abcdef".repeat(2)
        try {
            assertEquals(File(root, "$id/现场记录.xml"), DropFiles.resolve(root, id, "现场记录.xml"))
            for (name in listOf("..", "../key", "/root", "x\\y", "a\u0000b", "a\nb")) {
                assertTrue(runCatching { DropFiles.resolve(root, id, name) }.isFailure)
            }
            assertTrue(runCatching { DropFiles.resolve(root, "../test", "x.apk") }.isFailure)
            val link = File(root, id)
            Files.createSymbolicLink(link.toPath(), root.toPath().parent)
            assertTrue(runCatching { DropFiles.resolve(root, id, "a.apk") }.isFailure)
            link.delete()
        } finally { root.delete() }
    }

    @Test fun streams512MiBWithoutAllocatingPayload() {
        val size = 512L * 1024 * 1024
        var remaining = size
        var received = 0L
        val source = object : InputStream() {
            override fun read(): Int = error("use buffered reads")
            override fun read(b: ByteArray, off: Int, len: Int): Int {
                if (remaining == 0L) return -1
                val n = minOf(remaining, len.toLong()).toInt()
                assertTrue(len <= 65536)
                remaining -= n
                return n
            }
        }
        val sink = object : OutputStream() {
            override fun write(b: Int) = error("use buffered writes")
            override fun write(b: ByteArray, off: Int, len: Int) { received += len }
        }
        assertEquals(size, DropFiles.copy(source, sink))
        assertEquals(size, received)
    }

    @Test fun preservesBytesAndEnforcesLimit() {
        val bytes = ByteArray(1025) { (it * 23).toByte() }
        val out = ByteArrayOutputStream()
        assertEquals(1025L, DropFiles.copy(bytes.inputStream(), out, 1025))
        assertArrayEquals(bytes, out.toByteArray())
        assertTrue(runCatching { DropFiles.copy(bytes.inputStream(), out, 1024) }.isFailure)
    }
}
