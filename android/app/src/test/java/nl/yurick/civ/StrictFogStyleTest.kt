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
    fun styleUsesAuthenticatedTilesAndNeutralBackground() {
        val file = File("src/main/assets/civ_map_style.json")
        assertTrue("run tests from android/app or repository android directory", file.isFile || File("app/$file").isFile)
        val actual = if (file.isFile) file else File("app/$file")
        val raw = actual.readText()
        val style = Json.parseToJsonElement(raw).jsonObject
        assertEquals(setOf("overworld-tiles"), style["sources"]!!.jsonObject.keys)
        val tilesUrl = style["sources"]!!.jsonObject["overworld-tiles"]!!.jsonObject["tiles"]!!.jsonArray[0].jsonPrimitive.content
        assertTrue("tile URL must use authenticated /api/v1/tiles endpoint", tilesUrl.startsWith("__TILE_BASE_URL__/api/v1/tiles/{z}/{x}/{y}.png"))
        assertFalse("must not reference public /tiles/ path", tilesUrl.contains("__TILE_BASE_URL__/tiles/"))
        val bg = style["layers"]!!.jsonArray[0].jsonObject
        assertEquals("background", bg["type"]!!.jsonPrimitive.content)
        assertEquals("#D8D2C4", bg["paint"]!!.jsonObject["background-color"]!!.jsonPrimitive.content)
        assertEquals("overworld-base", style["layers"]!!.jsonArray[1].jsonObject["id"]!!.jsonPrimitive.content)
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
