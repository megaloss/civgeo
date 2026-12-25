package nl.yurick.civ.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import nl.yurick.civ.R

data class KinUiSpec(
    val id: String,
    val name: String,
    val paletteLabel: String,
    val perkSummary: String,
    val accent: Color,
)

object KinCatalog {
    val ALL_SPRITE_KEYS: List<String> = listOf("elf", "dwarf", "halfling", "riverkin", "arcankin", "orc").flatMap { kin ->
        (1..4).map { tier -> "kin_${kin}_t${tier}" }
    }

    val options: List<KinUiSpec> = listOf(
        KinUiSpec(
            id = "elf",
            name = "Woodland Elves",
            paletteLabel = "Emerald & Gold",
            perkSummary = "+10% walk credit, +1 Wood on trees",
            accent = Color(0xFF2E9E52),
        ),
        KinUiSpec(
            id = "dwarf",
            name = "Hearth Dwarves",
            paletteLabel = "Terracotta & Brass",
            perkSummary = "+1 Stone on rocks, -10% Wood/Stone builds",
            accent = Color(0xFFC85A38),
        ),
        KinUiSpec(
            id = "halfling",
            name = "Polder Halflings",
            paletteLabel = "Honey & Red Cap",
            perkSummary = "+10% Food & Farms, +1c Granary & NPC trade",
            accent = Color(0xFFD98E1F),
        ),
        KinUiSpec(
            id = "riverkin",
            name = "Riverkin",
            paletteLabel = "Aqua & Coral",
            perkSummary = "Lucky Fishing odds, +10% Trail/Spawn coins",
            accent = Color(0xFF2497B8),
        ),
        KinUiSpec(
            id = "arcankin",
            name = "Arcankin",
            paletteLabel = "Indigo & Cyan",
            perkSummary = "+15% Study & first-hex Sci, -5% Tech Sci",
            accent = Color(0xFF4840A8),
        ),
        KinUiSpec(
            id = "orc",
            name = "Vanguard Orcs",
            paletteLabel = "Crimson & Bronze",
            perkSummary = "+15% Era, +5c Storms, Frontiers & Outposts",
            accent = Color(0xFFC83838),
        ),
    )

    fun specById(id: String?): KinUiSpec? =
        options.firstOrNull { it.id.equals(id, ignoreCase = true) }

    fun tierLabel(tier: Int): String = when (tier) {
        1 -> "Tier 1 (Era I–II)"
        2 -> "Tier 2 (Era III–IV)"
        3 -> "Tier 3 (Era V–VI)"
        else -> "Tier 4 (Era VII)"
    }

    fun drawableRes(spriteKey: String?): Int = when (spriteKey) {
        "kin_elf_t1" -> R.drawable.kin_elf_t1
        "kin_elf_t2" -> R.drawable.kin_elf_t2
        "kin_elf_t3" -> R.drawable.kin_elf_t3
        "kin_elf_t4" -> R.drawable.kin_elf_t4
        "kin_dwarf_t1" -> R.drawable.kin_dwarf_t1
        "kin_dwarf_t2" -> R.drawable.kin_dwarf_t2
        "kin_dwarf_t3" -> R.drawable.kin_dwarf_t3
        "kin_dwarf_t4" -> R.drawable.kin_dwarf_t4
        "kin_halfling_t1" -> R.drawable.kin_halfling_t1
        "kin_halfling_t2" -> R.drawable.kin_halfling_t2
        "kin_halfling_t3" -> R.drawable.kin_halfling_t3
        "kin_halfling_t4" -> R.drawable.kin_halfling_t4
        "kin_riverkin_t1" -> R.drawable.kin_riverkin_t1
        "kin_riverkin_t2" -> R.drawable.kin_riverkin_t2
        "kin_riverkin_t3" -> R.drawable.kin_riverkin_t3
        "kin_riverkin_t4" -> R.drawable.kin_riverkin_t4
        "kin_arcankin_t1" -> R.drawable.kin_arcankin_t1
        "kin_arcankin_t2" -> R.drawable.kin_arcankin_t2
        "kin_arcankin_t3" -> R.drawable.kin_arcankin_t3
        "kin_arcankin_t4" -> R.drawable.kin_arcankin_t4
        "kin_orc_t1" -> R.drawable.kin_orc_t1
        "kin_orc_t2" -> R.drawable.kin_orc_t2
        "kin_orc_t3" -> R.drawable.kin_orc_t3
        "kin_orc_t4" -> R.drawable.kin_orc_t4
        else -> R.drawable.player_ally
    }
}

@Composable
fun KinPickerGrid(
    selectedKin: String,
    onSelect: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier = modifier,
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        KinCatalog.options.chunked(2).forEach { pair ->
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                pair.forEach { spec ->
                    val selected = selectedKin == spec.id
                    Surface(
                        modifier = Modifier
                            .weight(1f)
                            .clickable { onSelect(spec.id) },
                        shape = MaterialTheme.shapes.medium,
                        color = if (selected) {
                            spec.accent.copy(alpha = 0.14f)
                        } else {
                            MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.45f)
                        },
                        border = BorderStroke(
                            width = if (selected) 2.dp else 1.dp,
                            color = if (selected) spec.accent else MaterialTheme.colorScheme.outline.copy(alpha = 0.25f),
                        ),
                    ) {
                        Column(
                            modifier = Modifier.padding(8.dp),
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.spacedBy(4.dp),
                        ) {
                            Image(
                                painter = painterResource(KinCatalog.drawableRes("kin_${spec.id}_t1")),
                                contentDescription = spec.name,
                                modifier = Modifier.size(44.dp),
                            )
                            Text(
                                text = spec.name,
                                style = MaterialTheme.typography.labelMedium,
                                fontWeight = FontWeight.Bold,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            Text(
                                text = spec.perkSummary,
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.78f),
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
fun OneTimeKinPickerDialog(
    isBusy: Boolean,
    errorText: String? = null,
    onConfirm: (String) -> Unit,
) {
    var selected by remember { mutableStateOf("halfling") }
    AlertDialog(
        onDismissRequest = { /* One-time choice required for accounts with unset kin. */ },
        title = {
            Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text("Choose Your Kin", fontWeight = FontWeight.Bold)
                Text(
                    text = "Your avatar evolves across Eras I–VII with subtle perks.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.75f),
                )
            }
        },
        text = {
            Column(
                modifier = Modifier
                    .heightIn(max = 380.dp)
                    .verticalScroll(rememberScrollState()),
            ) {
                KinPickerGrid(
                    selectedKin = selected,
                    onSelect = { selected = it },
                )
                if (!errorText.isNullOrBlank()) {
                    Spacer(modifier = Modifier.height(8.dp))
                    Text(
                        text = errorText,
                        color = MaterialTheme.colorScheme.error,
                        style = MaterialTheme.typography.bodySmall,
                    )
                }
            }
        },
        confirmButton = {
            Button(
                onClick = { onConfirm(selected) },
                enabled = !isBusy,
            ) {
                Text(if (isBusy) "Saving..." else "Confirm ${KinCatalog.specById(selected)?.name ?: "Kin"}")
            }
        },
    )
}
