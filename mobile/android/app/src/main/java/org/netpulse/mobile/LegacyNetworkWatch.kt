package org.netpulse.mobile

// A null value marks a non-cellular link. Missing networks are different
// from an existing cellular network whose suspended flag is false.
internal class LegacyNetworkWatch<N>(
    private val active: N?,
    private val links: Map<N, Boolean?>
) {
    fun changed(current: N?, visible: Set<N>, isPaused: (N) -> Boolean): Boolean {
        if (current != active || visible != links.keys) return true
        return links.any { (network, paused) -> paused != null && isPaused(network) != paused }
    }
}
