package nl.yurick.civ

import nl.yurick.civ.ui.RelicCatalog
import nl.yurick.civ.ui.drawableForSpriteKey
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class RelicCatalogTest {
    @Test
    fun allRelicEntriesHaveUniqueKeysAndValidDrawables() {
        assertEquals(31, RelicCatalog.entries.size)
        val keys = RelicCatalog.entries.map { it.spriteKey }.toSet()
        assertEquals(31, keys.size)
        val regex = Regex("^relic_[a-z0-9_]+$")
        for (entry in RelicCatalog.entries) {
            assertTrue("Invalid sprite key: ${entry.spriteKey}", regex.matches(entry.spriteKey))
            assertTrue("Empty display name for ${entry.spriteKey}", entry.displayName.isNotBlank())
            assertNotEquals(0, entry.drawableRes)
            assertEquals(entry.drawableRes, drawableForSpriteKey(entry.spriteKey))
        }
        assertEquals(R.drawable.relic_treasure_chest, drawableForSpriteKey("relic_treasure_chest"))
        assertEquals(R.drawable.relic_golden_crown_pin, drawableForSpriteKey("relic_golden_crown_pin"))
        assertEquals(R.drawable.relic_ancient_ruin_pedestal, drawableForSpriteKey("relic_ancient_ruin_pedestal"))
        assertEquals(R.drawable.relic_ancient_ruin_pedestal, drawableForSpriteKey(null))
        assertEquals(R.drawable.relic_ancient_ruin_pedestal, drawableForSpriteKey("unknown_key"))
    }
}
