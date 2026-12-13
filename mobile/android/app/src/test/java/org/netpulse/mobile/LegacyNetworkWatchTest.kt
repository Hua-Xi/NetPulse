package org.netpulse.mobile

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class LegacyNetworkWatchTest {
    @Test fun lostLinkIsNotAnUnsuspendedLink() {
        val mobile = LegacyNetworkWatch(7, mapOf(7 to false))
        assertTrue(mobile.changed(7, emptySet()) { false })
        assertTrue(mobile.changed(null, emptySet()) { error("lost bearer") })
        assertFalse(mobile.changed(7, setOf(7)) { false })
        assertTrue(mobile.changed(7, setOf(7)) { true })
        assertTrue(LegacyNetworkWatch(7, mapOf(7 to true)).changed(7, setOf(7)) { false })
    }

    @Test fun restoreAndSameAddressReplacementAreDetectedByIdentity() {
        val offline = LegacyNetworkWatch<Int>(null, emptyMap())
        assertFalse(offline.changed(null, emptySet()) { error("no link") })
        assertTrue(offline.changed(null, setOf(4)) { false })
        val both = LegacyNetworkWatch(7, mapOf(7 to false, 4 to null))
        assertTrue(both.changed(4, setOf(4, 7)) { false })
        assertTrue(both.changed(7, setOf(5, 7)) { false })
        assertTrue(both.changed(7, setOf(7)) { false })
        assertFalse(both.changed(7, setOf(4, 7)) { it == 4 })
    }
}
