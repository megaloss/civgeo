package nl.yurick.civ

import nl.yurick.civ.ui.fieldGuideForFinding
import nl.yurick.civ.ui.fieldGuideForResourceNode
import nl.yurick.civ.ui.fieldGuideForStructure
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class FieldGuideTest {
    @Test
    fun fieldGuideLookupsCoverStructuresNodesAndFindings() {
        val hut = fieldGuideForStructure("hut", 4)
        assertEquals("Citadel", hut.title)
        assertTrue(hut.stats.any { it.second.contains("k <= 1") })

        val ws = fieldGuideForStructure("workshop", 2)
        assertEquals("Steam Factory", ws.title)
        assertTrue(ws.upgradePath!!.contains("Solar Fab"))

        val fish = fieldGuideForResourceNode("food_fish")
        assertEquals("Canal Fishing Spot", fish.title)
        assertTrue(fish.lore.contains("Golden Koi"))

        val relic = fieldGuideForFinding("rare_relic", "Crown of Delft")
        assertEquals("Crown of Delft", relic.title)
        assertTrue(relic.subtitle.contains("Exclusive"))
    }
}
