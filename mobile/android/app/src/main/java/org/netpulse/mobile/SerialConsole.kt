package org.netpulse.mobile

import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.hardware.usb.UsbManager
import android.net.Uri
import android.os.Build
import com.hoho.android.usbserial.driver.UsbSerialPort
import com.hoho.android.usbserial.driver.UsbSerialProber
import org.json.JSONArray
import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.nio.ByteBuffer
import java.nio.CharBuffer
import java.nio.charset.CodingErrorAction
import java.util.UUID
import java.util.concurrent.Executors

internal class SerialConsole(private val context: Context) {
    private data class Choice(val id: String, val port: UsbSerialPort)
    private data class Attempt(val choice: Choice, val baud: Int, val nonce: String = UUID.randomUUID().toString())

    private val usb = context.getSystemService(Context.USB_SERVICE) as? UsbManager
    private val worker = Executors.newSingleThreadExecutor()
    private val action = context.packageName + ".USB_PERMISSION." + UUID.randomUUID()
    private val output = ByteArrayOutputStream()
    private var dropped = false
    private var state = "closed"
    private var error = ""
    private var current: Attempt? = null
    private var activePort: UsbSerialPort? = null
    private var destroyed = false

    private val receiver = object : BroadcastReceiver() {
        override fun onReceive(ctx: Context, intent: Intent) {
            synchronized(this@SerialConsole) {
                val attempt = current ?: return
                val device = attempt.choice.port.driver.device
                if (intent.action == UsbManager.ACTION_USB_DEVICE_DETACHED) {
                    if (usb?.deviceList?.containsKey(device.deviceName) != true) fail(attempt, "串口已拔出")
                } else if (intent.action == action && intent.data?.schemeSpecificPart == attempt.nonce && state == "pending") {
                    if (usb?.hasPermission(device) == true) connect(attempt) else fail(attempt, "USB 授权已取消")
                }
            }
        }
    }

    init {
        // Use separate filters: specifying a URI scheme on the detach filter also would hide detach broadcasts.
        val permission = IntentFilter(action).apply { addDataScheme("netpulse-usb") }
        register(permission)
        register(IntentFilter(UsbManager.ACTION_USB_DEVICE_DETACHED))
    }

    @Suppress("DEPRECATION")
    private fun register(filter: IntentFilter) {
        if (Build.VERSION.SDK_INT >= 33) context.registerReceiver(receiver, filter, Context.RECEIVER_NOT_EXPORTED)
        else context.registerReceiver(receiver, filter)
    }

    private fun choices(): List<Choice> {
        val manager = usb ?: return emptyList()
        return UsbSerialProber.getDefaultProber().findAllDrivers(manager).flatMap { driver ->
            driver.ports.map { port -> Choice("${driver.device.deviceId}:${port.portNumber}", port) }
        }
    }

    fun list(): JSONObject {
        val ports = JSONArray()
        for (item in choices()) {
            val port = item.port
            val device = port.driver.device
            val chip = port.driver.javaClass.simpleName.removeSuffix("SerialDriver")
            val label = "%s · %04X:%04X · 端口 %d".format(chip, device.vendorId, device.productId, port.portNumber + 1)
            ports.put(JSONObject().put("id", item.id).put("label", label))
        }
        return JSONObject().put("ports", ports)
    }

    @Synchronized fun open(id: String, baud: Int) {
        check(!destroyed) { "串口页面已关闭" }
        check(state != "pending" && state != "open") { "请先关闭当前串口" }
        require(baud == 9600 || baud == 115200) { "串口仅支持 9600 或 115200" }
        val manager = checkNotNull(usb) { "设备不支持 USB Host" }
        val choice = choices().singleOrNull { it.id == id } ?: throw IllegalArgumentException("未找到所选串口")
        val attempt = Attempt(choice, baud)
        val device = choice.port.driver.device
        current = attempt
        state = "pending"
        error = ""
        output.reset()
        dropped = false
        try {
            if (manager.hasPermission(device)) { connect(attempt); return }
            val intent = Intent(action, Uri.fromParts("netpulse-usb", attempt.nonce, null)).setPackage(context.packageName)
            // Permission is verified directly with UsbManager. We do not trust mutable broadcast extras.
            val pending = PendingIntent.getBroadcast(context, 0, intent, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_ONE_SHOT)
            manager.requestPermission(device, pending)
        } catch (e: Exception) {
            fail(attempt, "无法申请 USB 串口授权")
            throw IllegalStateException(error, e)
        }
    }

    private fun connect(attempt: Attempt) {
        worker.execute {
            val port = attempt.choice.port
            try {
                if (!isCurrent(attempt)) return@execute
                val manager = checkNotNull(usb)
                val connection = manager.openDevice(port.driver.device) ?: error("无法打开 USB 设备")
                // UsbSerialPort takes ownership of the connection, including releasing it if open fails.
                port.open(connection)
                port.setParameters(attempt.baud, 8, UsbSerialPort.STOPBITS_1, UsbSerialPort.PARITY_NONE)
                synchronized(this) {
                    if (current !== attempt) return@execute
                    activePort = port
                    state = "open"
                }
                val buffer = ByteArray(4096)
                while (isCurrent(attempt)) {
                    val n = port.read(buffer, 200)
                    synchronized(this) {
                        if (current === attempt && n > 0) {
                            if (output.size() + n > 65536) { output.reset(); dropped = true }
                            output.write(buffer, 0, n)
                        }
                    }
                }
            } catch (_: Exception) {
                synchronized(this) { fail(attempt, "USB 串口连接中断，请检查线缆和授权") }
            } finally {
                runCatching { if (port.isOpen) port.close() }
            }
        }
    }

    @Synchronized private fun isCurrent(attempt: Attempt) = current === attempt && !destroyed

    // Keep a partial UTF-8 character until the next poll. Network equipment can split characters across reads.
    @Synchronized fun poll(): JSONObject {
        val bytes = ByteBuffer.wrap(output.toByteArray())
        val chars = CharBuffer.allocate(bytes.remaining())
        val decoder = Charsets.UTF_8.newDecoder().onMalformedInput(CodingErrorAction.REPLACE)
            .onUnmappableCharacter(CodingErrorAction.REPLACE)
        decoder.decode(bytes, chars, state != "open")
        chars.flip()
        output.reset()
        if (bytes.hasRemaining()) output.write(bytes.array(), bytes.position(), bytes.remaining())
        val text = (if (dropped) "\r\n[串口输出过快，已跳过较早内容]\r\n" else "") + chars.toString()
        dropped = false
        return JSONObject().put("state", state).put("text", text).put("error", error)
    }

    fun write(connection: Connection, line: String, ticket: String): JSONObject {
        val (attempt, port) = synchronized(this) {
            check(state == "open") { "串口尚未打开" }
            Pair(checkNotNull(current), checkNotNull(activePort))
        }
        return guardedUsbWrite(connection, attempt.nonce, line, ticket) { bytes ->
            synchronized(this) {
                check(current === attempt && state == "open") { "串口会话已改变，请重新确认" }
                try { port.write(bytes, 1500) }
                catch (e: Exception) {
                    fail(attempt, "串口写入失败，请重新连接")
                    throw IllegalStateException("串口写入失败", e)
                }
            }
        }
    }

    private fun fail(attempt: Attempt, message: String) {
        if (current !== attempt) return
        current = null
        activePort = null
        state = "error"
        error = message
    }

    @Synchronized fun disconnect() {
        current = null
        activePort = null
        state = "closed"
        error = ""
    }

    @Synchronized fun destroy() {
        destroyed = true
        disconnect()
        context.unregisterReceiver(receiver)
        worker.shutdown()
    }
}
