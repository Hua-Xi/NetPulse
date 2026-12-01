package org.netpulse.mobile

import com.google.zxing.BarcodeFormat
import com.google.zxing.qrcode.QRCodeWriter
import org.junit.Assert.*
import org.junit.Test

class RemotePairingTest {
    @Test fun readsARealOfflineQrImage() {
        val encoded = QRCodeWriter().encode("http://10.2.3.4/field?view=camera&pin=048203", BarcodeFormat.QR_CODE, 180, 180)
        val pixels = IntArray(encoded.width * encoded.height) { i ->
            if (encoded[i % encoded.width, i / encoded.width]) 0xff000000.toInt() else 0xffffffff.toInt()
        }
        assertEquals(PairingAddress("http://10.2.3.4/field?view=camera", "048203"), RemotePairing.scan(encoded.width, encoded.height, pixels))
    }

    @Test fun fullPathAndQuerySurviveQrAndNoPinIsSentInTheAddress() {
        assertEquals(PairingAddress("http://10.1.2.3:7654/controls/mobile?view=a%2Fb#trace", "012345"),
            RemotePairing.parse("http://10.1.2.3:7654/controls/mobile?view=a%2Fb&p%69n=012345#trace"))
        assertEquals("000003", RemotePairing.parse("https://192.168.3.1/mobile\nPIN：000003").pin)
        assertEquals("", RemotePairing.parse("http://[fd01::cafe]/page").pin)
        assertEquals("555123", RemotePairing.parse("http://172.16.0.1","555123").pin)
    }
    @Test fun rejectForeignTargetsAndConflictingOrInvalidCodes() {
        for (bad in listOf("https://public.example", "http://127.0.0.1", "https://8.8.8.8",
            "javascript:foo", "file:///tmp", "http://user@10.1.2.3", "http://192.168.1.1:65536",
            "http://10.1.2.3//another/path", "http://010.0.0.1", "http://10.1.1.2/?pin=a12000",
            "http://10.1.1.2/#?pin=123456","http://10.1.2.3/?pin=000000&PIN=000001")) {
            assertTrue("accepted invalid QR", runCatching { RemotePairing.parse(bad) }.isFailure)
        }
        assertTrue(runCatching { RemotePairing.parse("http://10.0.0.1/?pin=654321","123456") }.isFailure)
    }
}
