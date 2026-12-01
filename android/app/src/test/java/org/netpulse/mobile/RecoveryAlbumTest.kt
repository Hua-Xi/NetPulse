package org.netpulse.mobile

import java.io.InputStream
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class RecoveryAlbumTest {
    @Test fun readsRealImagePixelsUsingTheAlbumPickerDecoder() {
        // Host-side ImageIO is used only to read the fixture. Android production uses
        // BitmapFactory then Bitmap.getPixels. Both feed the same ZXing readQR method.
        // Resolve the JDK-only codec at test runtime; the Android boot classpath omits it.
        val read = Class.forName("javax.imageio.ImageIO").getMethod("read", InputStream::class.java)
        val integer = Int::class.javaPrimitiveType!!
        for (format in listOf("png", "jpg")) {
            val photo = requireNotNull(javaClass.getResourceAsStream("/recovery/device.$format")).use {
                requireNotNull(read.invoke(null, it))
            }
            val cls = photo.javaClass
            val width = cls.getMethod("getWidth").invoke(photo) as Int
            val height = cls.getMethod("getHeight").invoke(photo) as Int
            val rgb = cls.getMethod("getRGB", integer, integer, integer, integer, IntArray::class.java, integer, integer)
            val pixels = rgb.invoke(photo, 0, 0, width, height, null, 0, width) as IntArray
            assertEquals("FIXTURE-DEVICE-QR:abc123/1+2", RemotePairing.readQR(width, height, pixels))
        }
        assertTrue(runCatching { RemotePairing.readQR(160, 160, IntArray(160 * 160)) }.isFailure)
    }
}
