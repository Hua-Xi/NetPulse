package org.netpulse.mobile

import org.junit.Assert.*
import org.junit.Test

class WallPreferencesTest {
    private val wall = """{"slots":[{"position":2,"id":1,"url":"http://192.168.1.4","vendor":"onvif","channel":1,"requiresCredentials":true}],"size":4,"period":1,"running":false,"blocked":["192.168.1.4"],"filter":"all"}"""
    @Test fun acceptsLocalLayoutOnly() {
        assertTrue(WallPreferences.isKey("cctv-wall:default"))
        assertFalse(WallPreferences.isKey("cctv-wall:"))
        assertTrue(WallPreferences.valid(wall))
        for (bad in listOf(wall.replace("\"id\":1", "\"user\":\"visitor\",\"id\":1"),
            wall.replace("\"url\":", "\"password\":\"fixture\",\"url\":"),
            wall.replace("http://192.168.1.4","http://user:pass@192.168.1.4"),
            wall.replace("http://192.168.1.4","http://192.168.1.4/?token=x"),
            wall.replace("[\"192.168.1.4\"]","[\"192.168.1.4/?secret=x\"]"))) {
            assertFalse(WallPreferences.valid(bad))
        }
    }
}
