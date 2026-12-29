package nl.yurick.civ

import nl.yurick.civ.ui.formatHudCount
import org.junit.Assert.assertEquals
import org.junit.Test

class HudFormatTest {

    @Test
    fun formatsSmallAndMediumCountsExact() {
        assertEquals("0", formatHudCount(0))
        assertEquals("999", formatHudCount(999))
        assertEquals("9999", formatHudCount(9999))
    }

    @Test
    fun formatsThousandsCompactly() {
        assertEquals("10k", formatHudCount(10_000))
        assertEquals("12.5k", formatHudCount(12_500))
        assertEquals("125k", formatHudCount(125_000))
    }

    @Test
    fun formatsMillionsCompactly() {
        assertEquals("1M", formatHudCount(1_000_000))
        assertEquals("1.5M", formatHudCount(1_500_000))
    }
}
