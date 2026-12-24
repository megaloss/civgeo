package nl.yurick.civ

import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

class StrictFogStyleTest {
    @Test
    fun styleHasOnlyNeutralLocalBackgroundAndNoRemoteMapData() {
        val file = File("src/main/assets/civ_map_style.json")
        assertTrue("run tests from android/app or repository android directory", file.isFile || File("app/$file").isFile)
        val actual = if (file.isFile) file else File("app/$file")
        val raw = actual.readText()
        val style = Json.parseToJsonElement(raw).jsonObject
        assertEquals(emptySet<String>(), style["sources"]!!.jsonObject.keys)
        assertEquals(1, style["layers"]!!.jsonArray.size)
        assertEquals("background", style["layers"]!!.jsonArray[0].jsonObject["type"]!!.jsonPrimitive.content)
        for (forbidden in listOf("raster", "tiles", "places", "glyphs", "http://", "https://", "__TILE_BASE_URL__", ".pbf")) {
            assertFalse("style contains $forbidden", raw.contains(forbidden))
        }
    }

    @Test
    fun fogAndShroudLayersAreFullyOpaque() {
        val file = File("src/main/java/nl/yurick/civ/ui/WorldMapScreen.kt")
        val actual = if (file.isFile) file else File("app/$file")
        val source = actual.readText()
        for (layer in listOf(
            "shroud-fill",
            "shroud-edge-feather",
            "fog-edge-shadow",
            "fog-fill",
            "fog-wisps-fill",
            "fog-edge-feather",
        )) {
            val start = source.indexOf("\"$layer\"")
            assertTrue("missing layer $layer", start >= 0)
            val end = source.indexOf("\n    )", start)
            assertTrue("unterminated layer $layer", end > start)
            val block = source.substring(start, end)
            assertTrue("$layer is translucent: $block", block.contains("Opacity(1.0f)"))
        }
    }
}
