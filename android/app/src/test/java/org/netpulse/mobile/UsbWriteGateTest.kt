package org.netpulse.mobile

import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.json.JSONObject
import org.junit.After
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assert.assertThrows
import org.junit.Before
import org.junit.Test
import java.net.InetAddress
import java.util.concurrent.TimeUnit

class UsbWriteGateTest {
    private val server = MockWebServer()
    private lateinit var local: Connection
    private val writes = mutableListOf<ByteArray>()

    @Before fun setup() {
        server.start(InetAddress.getByName("127.0.0.1"), 0)
        local = Connection(server.port, "test-session-nonce")
    }

    private fun reply(status: Int, text: String) {
        server.enqueue(MockResponse().setResponseCode(status).setBody(text))
    }

    private fun nextRequest(): JSONObject {
        val req = checkNotNull(server.takeRequest(2, TimeUnit.SECONDS))
        assertEquals("POST", req.method)
        assertEquals("/api/switch/guard", req.path)
        assertEquals(local.token, req.getHeader("X-NetPulse-Token"))
        assertEquals(local.origin + "/app/index.html", req.getHeader("Referer"))
        return JSONObject(req.body.readUtf8())
    }

    @After fun tearDown() { server.shutdown() }

    @Test fun approvalBelongsToExactConnectionAndLine() {
        val line = "description 设备间"
        reply(200, """{"confirm":true,"ticket":"once"}""")
        val challenge = guardedUsbWrite(local, "first", line, "") { writes.add(it) }
        assertEquals("once", challenge.getString("ticket"))
        assertTrue(writes.isEmpty())
        assertEquals("", nextRequest().getString("ticket"))
        reply(200, """{"allowed":true}""")
        guardedUsbWrite(local, "first", line, "once") { writes.add(it) }
        val sent = nextRequest()
        assertEquals("usb:first", sent.getString("session"))
        assertEquals("once", sent.getString("ticket"))
        assertEquals(line, sent.getString("line"))
        assertArrayEquals((line + "\r").toByteArray(Charsets.UTF_8), writes.single())
    }

    @Test fun missingOrRejectedApprovalNeverReachesUsb() {
        for (reply in listOf(200 to "{}", 200 to """{"allowed":"true"}""", 200 to """{"confirm":true}""",
            403 to """{"error":"denied"}""")) {
            reply(reply.first, reply.second)
            assertThrows(IllegalStateException::class.java) {
                guardedUsbWrite(local, "first", "show version", "") { writes.add(it) }
            }
        }
        for (bad in listOf("show version\n", "中".repeat(342))) {
            assertThrows(IllegalArgumentException::class.java) {
                guardedUsbWrite(local, "first", bad, "") { writes.add(it) }
            }
        }
        assertEquals(4, server.requestCount)
        assertTrue(writes.isEmpty())
    }
}
