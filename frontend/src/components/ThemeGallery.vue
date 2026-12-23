<script setup lang="ts">
import { computed } from 'vue'
import {
  NButton,
  NIcon,
  NRadioButton,
  NRadioGroup,
  NSpace,
  NTag,
  NText,
  NTooltip,
  useMessage,
} from 'naive-ui'
import { CheckmarkCircle, ColorPaletteOutline, RefreshOutline } from '@vicons/ionicons5'
import { useAppStore } from '../stores/app'
import { useSettingsStore } from '../stores/settings'
import {
  ACCENT_SWATCHES,
  THEME_PRESETS,
  type ThemeDensityMode,
  type ThemePresetId,
  type ThemeRadiusMode,
} from '../themes/presets'

withDefaults(
  defineProps<{
    compact?: boolean
  }>(),
  {
    compact: false,
  }
)

const message = useMessage()
const appStore = useAppStore()
const settingsStore = useSettingsStore()

const currentThemeSetting = computed(() => appStore.themeSetting)
const currentAccent = computed(() => (settingsStore.current?.themeAccent || '').toUpperCase())
const currentRadius = computed<ThemeRadiusMode>(() => {
  const r = settingsStore.current?.themeRadius
  return r === 'sharp' || r === 'soft' ? r : 'islands'
})
const currentDensity = computed<ThemeDensityMode>(() => {
  return settingsStore.current?.themeDensity === 'compact' ? 'compact' : 'comfortable'
})

async function selectTheme(nextTheme: 'auto' | ThemePresetId) {
  try {
    await settingsStore.patchSettings({ theme: nextTheme })
  } catch (err) {
    message.error(`切换主题失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function selectAccent(accent: string) {
  try {
    await settingsStore.patchSettings({ themeAccent: accent })
  } catch (err) {
    message.error(`更新强调色失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function selectRadius(radius: ThemeRadiusMode) {
  try {
    await settingsStore.patchSettings({ themeRadius: radius })
  } catch (err) {
    message.error(`更新圆角风格失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function selectDensity(density: ThemeDensityMode) {
  try {
    await settingsStore.patchSettings({ themeDensity: density })
  } catch (err) {
    message.error(`更新界面密度失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function handleCustomColorInput(ev: Event) {
  const target = ev.target as HTMLInputElement | null
  if (target?.value) {
    await selectAccent(target.value.toUpperCase())
  }
}

async function handleResetAppearance() {
  try {
    await settingsStore.patchSettings({
      theme: 'fluent-dark',
      themeAccent: '',
      themeRadius: 'islands',
      themeDensity: 'comfortable',
    })
    message.success('已恢复 Win11 Fluent Dark 默认外观')
  } catch (err) {
    message.error(`恢复外观失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}
</script>

<template>
  <n-space vertical :size="compact ? 12 : 16">
    <n-space align="center" justify="space-between" wrap>
      <n-space align="center" :size="8">
        <n-button
          size="tiny"
          :type="currentThemeSetting === 'auto' ? 'primary' : 'default'"
          :secondary="currentThemeSetting !== 'auto'"
          @click="selectTheme('auto')"
        >
          跟随系统明暗（Fluent）
        </n-button>
        <n-text depth="3" style="font-size: 12px">
          当前生效：<strong>{{ appStore.activePreset.name }}</strong>
        </n-text>
      </n-space>

      <n-button size="tiny" quaternary @click="handleResetAppearance">
        <template #icon><n-icon><RefreshOutline /></n-icon></template>
        恢复默认皮肤
      </n-button>
    </n-space>

    <div
      :style="{
        display: 'grid',
        gridTemplateColumns: compact ? 'repeat(2, minmax(0, 1fr))' : 'repeat(auto-fill, minmax(195px, 1fr))',
        gap: compact ? '8px' : '10px',
      }"
    >
      <button
        v-for="preset in THEME_PRESETS"
        :key="preset.id"
        type="button"
        class="dm-preset-card"
        :class="{ 'is-active': currentThemeSetting === preset.id }"
        :aria-pressed="currentThemeSetting === preset.id"
        @click="selectTheme(preset.id)"
      >
        <!-- Mini Islands UI Preview -->
        <div
          class="dm-preset-preview"
          :style="{
            backgroundColor: preset.palette.canvasBg,
            borderColor: preset.palette.borderStrong,
          }"
        >
          <div
            class="dm-preview-sider"
            :style="{ backgroundColor: preset.palette.islandBg, borderColor: preset.palette.border }"
          >
            <span
              class="dm-preview-pill"
              :style="{ backgroundColor: preset.palette.accent }"
            />
            <span
              class="dm-preview-line"
              :style="{ backgroundColor: preset.palette.textMuted }"
            />
          </div>
          <div class="dm-preview-main">
            <div
              class="dm-preview-bar"
              :style="{ backgroundColor: preset.palette.islandBg, borderColor: preset.palette.border }"
            >
              <span
                class="dm-preview-dot"
                :style="{ backgroundColor: preset.palette.success }"
              />
              <span
                class="dm-preview-dot"
                :style="{ backgroundColor: preset.palette.warning }"
              />
              <span
                class="dm-preview-dot"
                :style="{ backgroundColor: preset.palette.accent }"
              />
            </div>
            <div
              class="dm-preview-card"
              :style="{ backgroundColor: preset.palette.cardBg, borderColor: preset.palette.border }"
            >
              <span
                class="dm-preview-line wide"
                :style="{ backgroundColor: preset.palette.textPrimary }"
              />
              <span
                class="dm-preview-line"
                :style="{ backgroundColor: preset.palette.textSecondary }"
              />
            </div>
          </div>
        </div>

        <div class="dm-preset-meta">
          <div style="display: flex; align-items: center; justify-content: space-between; gap: 6px">
            <span class="dm-preset-name">{{ preset.name }}</span>
            <n-icon
              v-if="currentThemeSetting === preset.id"
              size="15"
              :color="appStore.themeBundle.effectiveAccent"
            >
              <CheckmarkCircle />
            </n-icon>
            <n-tag
              v-else-if="preset.badge && !compact"
              size="tiny"
              :bordered="false"
              :type="preset.isDark ? 'info' : 'success'"
            >
              {{ preset.badge }}
            </n-tag>
          </div>
          <div v-if="!compact" class="dm-preset-sub">{{ preset.subtitle }}</div>
        </div>
      </button>
    </div>

    <!-- Fine-tune controls -->
    <div class="dm-surface-tile" style="padding: 10px 12px">
      <n-space vertical :size="10">
        <div style="display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 8px">
          <n-space align="center" :size="6">
            <n-icon size="15"><ColorPaletteOutline /></n-icon>
            <n-text style="font-size: 12px; font-weight: 600">主强调色</n-text>
            <n-text depth="3" style="font-size: 11px">
              {{ currentAccent || `预设 (${appStore.activePreset.palette.accent})` }}
            </n-text>
          </n-space>

          <n-space align="center" :size="6">
            <n-tooltip v-for="sw in ACCENT_SWATCHES" :key="sw.label">
              <template #trigger>
                <button
                  type="button"
                  class="dm-swatch-btn"
                  :class="{ 'is-selected': currentAccent === sw.value }"
                  :aria-label="sw.label"
                  :aria-pressed="currentAccent === sw.value"
                  :style="{
                    background: sw.value
                      ? sw.value
                      : `linear-gradient(135deg, ${appStore.activePreset.palette.accent}, ${appStore.activePreset.palette.info})`,
                  }"
                  @click="selectAccent(sw.value)"
                />
              </template>
              {{ sw.label }}
            </n-tooltip>

            <label class="dm-custom-color-wrap" title="自定义 HEX 颜色">
              <input
                type="color"
                :value="appStore.themeBundle.effectiveAccent"
                @change="handleCustomColorInput"
              />
              <span>自定义</span>
            </label>
          </n-space>
        </div>

        <div style="display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 10px">
          <n-space align="center" :size="8">
            <n-text style="font-size: 12px; font-weight: 600">圆角</n-text>
            <n-radio-group :value="currentRadius" size="small" @update:value="selectRadius">
              <n-radio-button value="sharp">锐利</n-radio-button>
              <n-radio-button value="islands">岛屿</n-radio-button>
              <n-radio-button value="soft">柔和</n-radio-button>
            </n-radio-group>
          </n-space>

          <n-space align="center" :size="8">
            <n-text style="font-size: 12px; font-weight: 600">密度</n-text>
            <n-radio-group :value="currentDensity" size="small" @update:value="selectDensity">
              <n-radio-button value="compact">紧凑</n-radio-button>
              <n-radio-button value="comfortable">舒适</n-radio-button>
            </n-radio-group>
          </n-space>
        </div>
      </n-space>
    </div>
  </n-space>
</template>

<style scoped>
.dm-preset-card {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 8px;
  border-radius: var(--dm-radius-card);
  border: 1px solid var(--dm-border);
  background-color: var(--dm-elevated-bg);
  color: var(--dm-text-primary);
  text-align: left;
  cursor: pointer;
  transition:
    border-color 0.16s ease,
    transform 0.14s ease,
    box-shadow 0.16s ease;
}

.dm-preset-card:hover {
  border-color: var(--dm-border-strong);
  transform: translateY(-1px);
}

.dm-preset-card.is-active {
  border-color: var(--dm-accent);
  box-shadow: 0 0 0 1px var(--dm-accent), 0 4px 12px var(--dm-accent-soft);
}

.dm-preset-preview {
  display: flex;
  gap: 4px;
  padding: 5px;
  height: 46px;
  border-radius: 6px;
  border: 1px solid transparent;
  box-sizing: border-box;
}

.dm-preview-sider {
  width: 24%;
  border-radius: 4px;
  border: 1px solid transparent;
  padding: 4px;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.dm-preview-pill {
  height: 5px;
  width: 100%;
  border-radius: 2px;
}

.dm-preview-main {
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.dm-preview-bar {
  height: 10px;
  border-radius: 3px;
  border: 1px solid transparent;
  padding: 0 4px;
  display: flex;
  align-items: center;
  gap: 3px;
}

.dm-preview-dot {
  width: 4px;
  height: 4px;
  border-radius: 999px;
}

.dm-preview-card {
  flex: 1;
  border-radius: 4px;
  border: 1px solid transparent;
  padding: 4px 5px;
  display: flex;
  flex-direction: column;
  justify-content: center;
  gap: 3px;
}

.dm-preview-line {
  height: 3px;
  width: 60%;
  border-radius: 2px;
  opacity: 0.7;
}

.dm-preview-line.wide {
  width: 82%;
  opacity: 0.95;
}

.dm-preset-meta {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.dm-preset-name {
  font-size: 12px;
  font-weight: 600;
  color: var(--dm-text-primary);
}

.dm-preset-sub {
  font-size: 11px;
  color: var(--dm-text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.dm-swatch-btn {
  width: 18px;
  height: 18px;
  border-radius: 999px;
  border: 2px solid transparent;
  cursor: pointer;
  padding: 0;
  transition: transform 0.14s ease, box-shadow 0.14s ease;
}

.dm-swatch-btn:hover {
  transform: scale(1.12);
}

.dm-swatch-btn.is-selected {
  border-color: var(--dm-text-primary);
  box-shadow: 0 0 0 2px var(--dm-accent-soft);
}

.dm-custom-color-wrap {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 11px;
  color: var(--dm-text-secondary);
  cursor: pointer;
  padding: 2px 6px;
  border-radius: var(--dm-radius-control);
  border: 1px solid var(--dm-border);
  background: var(--dm-card-bg);
}

.dm-custom-color-wrap input[type='color'] {
  width: 14px;
  height: 14px;
  padding: 0;
  border: none;
  background: transparent;
  cursor: pointer;
}
</style>
