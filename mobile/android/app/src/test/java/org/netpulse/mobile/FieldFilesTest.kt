package org.netpulse.mobile

import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.nio.charset.Charset

class FieldFilesTest {
    @get:Rule val tmp = TemporaryFolder()

    @Test fun boundsBeforeDecodeOrCopy() {
        assertEquals(1, FieldFiles.sample(1080, 1920))
        assertEquals(4, FieldFiles.sample(8000, 6000))
        assertThrows(IllegalArgumentException::class.java) { FieldFiles.sample(-1, 6000) }
        assertThrows(IllegalArgumentException::class.java) {
            FieldFiles.copy(byteArrayOf(1,2,3).inputStream(), tmp.newFile(), 2)
        }
    }
    @Test fun dxfAcceptsUtf8AndDeclaredChineseCodepage() {
        val source = tmp.newFile(); val dest = tmp.newFile()
        val drawing = "9\r\n\$DWGCODEPAGE\r\n  3\r\nANSI_936\r\n  1\r\n弱电间"
        source.writeBytes(drawing.toByteArray(Charset.forName("GBK")))
        FieldFiles.dxf(source, dest)
        assertEquals(drawing, dest.readText())
        source.writeText("\uFEFF设备间")
        FieldFiles.dxf(source, dest)
        assertEquals("设备间", dest.readText())
    }
    @Test fun binaryAndUnlabelledDxfAreRejected() {
        val source = tmp.newFile(); val dest = tmp.newFile()
        source.writeBytes(byteArrayOf(65,0,1))
        assertThrows(IllegalArgumentException::class.java) { FieldFiles.dxf(source, dest) }
        source.writeBytes(byteArrayOf(-1,-1,-1))
        assertThrows(IllegalArgumentException::class.java) { FieldFiles.dxf(source, dest) }
    }
}
