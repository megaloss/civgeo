package nl.yurick.civ.location

import nl.yurick.civ.data.GameSettings
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AlertNotifierTest {

    @Test
    fun shouldAlertFindingRespectsPerKindPreferences() {
        val relicsOnly = GameSettings(
            alertRareRelics = true,
            alertAncientRuins = false,
            alertResourceCaches = false,
        )
        assertTrue(AlertNotifier.shouldAlertFinding("rare_relic", relicsOnly))
        assertFalse(AlertNotifier.shouldAlertFinding("ancient_ruin", relicsOnly))
        assertFalse(AlertNotifier.shouldAlertFinding("resource_cache", relicsOnly))

        val ruinsAndCaches = GameSettings(
            alertRareRelics = false,
            alertAncientRuins = true,
            alertResourceCaches = true,
        )
        assertFalse(AlertNotifier.shouldAlertFinding("rare_relic", ruinsAndCaches))
        assertTrue(AlertNotifier.shouldAlertFinding("ancient_ruin", ruinsAndCaches))
        assertTrue(AlertNotifier.shouldAlertFinding("resource_cache", ruinsAndCaches))
    }
}
