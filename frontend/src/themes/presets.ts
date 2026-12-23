import type { GlobalThemeOverrides } from 'naive-ui'

export type ThemePresetId =
  | 'fluent-dark'
  | 'fluent-light'
  | 'islands-dark'
  | 'islands-light'
  | 'islands-darcula'
  | 'tokyo-night'
  | 'catppuccin-mocha'
  | 'catppuccin-latte'
  | 'nord'
  | 'emerald-dark'

export type ThemeSettingValue = 'auto' | ThemePresetId
export type ThemeRadiusMode = 'sharp' | 'islands' | 'soft'
export type ThemeDensityMode = 'compact' | 'comfortable'

export interface ThemeStyleOptions {
  accent?: string
  radius?: ThemeRadiusMode | string
  density?: ThemeDensityMode | string
}

export interface ThemePalette {
  canvasBg: string
  islandBg: string
  cardBg: string
  elevatedBg: string
  inputBg: string
  hoverBg: string
  border: string
  borderStrong: string
  textPrimary: string
  textSecondary: string
  textMuted: string
  accent: string
  success: string
  warning: string
  error: string
  info: string
  terminalBg: string
  terminalText: string
  terminalMuted: string
  terminalWarn: string
  terminalError: string
  scrollbarThumb: string
  scrollbarThumbHover: string
  shadowIsland: string
  shadowCard: string
}

export interface ThemePreset {
  id: ThemePresetId
  name: string
  subtitle: string
  badge?: string
  isDark: boolean
  palette: ThemePalette
}

export const ACCENT_SWATCHES: ReadonlyArray<{ label: string; value: string }> = [
  { label: '跟随主题', value: '' },
  { label: 'Win11 青蓝', value: '#0078D4' },
  { label: 'Islands 蓝', value: '#3574F0' },
  { label: '翡翠绿', value: '#10B981' },
  { label: '电光靛蓝', value: '#6366F1' },
  { label: '东京夜紫', value: '#BB9AF7' },
  { label: '极地青', value: '#06B6D4' },
  { label: '琥珀金', value: '#F59E0B' },
  { label: '玫瑰粉', value: '#EC4899' },
]

export const THEME_PRESETS: ReadonlyArray<ThemePreset> = [
  {
    id: 'fluent-dark',
    name: 'Win11 Fluent Dark',
    subtitle: 'Windows 11 深石板蓝灰与青蓝微透质感',
    badge: '默认推荐',
    isDark: true,
    palette: {
      canvasBg: '#14181F',
      islandBg: '#1B2029',
      cardBg: '#202631',
      elevatedBg: '#272E3B',
      inputBg: '#171B23',
      hoverBg: 'rgba(255, 255, 255, 0.065)',
      border: 'rgba(255, 255, 255, 0.09)',
      borderStrong: 'rgba(96, 205, 255, 0.34)',
      textPrimary: '#F3F6FA',
      textSecondary: '#B3C0D1',
      textMuted: '#7B8798',
      accent: '#0078D4',
      success: '#4ADE80',
      warning: '#FBBF24',
      error: '#F87171',
      info: '#60CDFF',
      terminalBg: '#10141A',
      terminalText: '#E5ECF4',
      terminalMuted: '#7B8798',
      terminalWarn: '#FBBF24',
      terminalError: '#F87171',
      scrollbarThumb: 'rgba(179, 192, 209, 0.22)',
      scrollbarThumbHover: 'rgba(96, 205, 255, 0.42)',
      shadowIsland: '0 8px 28px rgba(0, 0, 0, 0.38)',
      shadowCard: '0 2px 10px rgba(0, 0, 0, 0.22)',
    },
  },
  {
    id: 'fluent-light',
    name: 'Win11 Fluent Light',
    subtitle: 'Windows 11 云母浅蓝灰与清透白卡',
    badge: '配套浅色',
    isDark: false,
    palette: {
      canvasBg: '#EFF3F8',
      islandBg: '#F9FBFD',
      cardBg: '#FFFFFF',
      elevatedBg: '#F2F6FA',
      inputBg: '#FFFFFF',
      hoverBg: 'rgba(0, 120, 212, 0.055)',
      border: 'rgba(15, 23, 42, 0.08)',
      borderStrong: 'rgba(0, 120, 212, 0.28)',
      textPrimary: '#18202C',
      textSecondary: '#4A586E',
      textMuted: '#7D8CA3',
      accent: '#0067C0',
      success: '#16A34A',
      warning: '#D97706',
      error: '#DC2626',
      info: '#0078D4',
      terminalBg: '#161B22',
      terminalText: '#E6EDF3',
      terminalMuted: '#8B949E',
      terminalWarn: '#F2CC60',
      terminalError: '#FF7B72',
      scrollbarThumb: 'rgba(15, 23, 42, 0.18)',
      scrollbarThumbHover: 'rgba(0, 103, 192, 0.35)',
      shadowIsland: '0 4px 20px rgba(15, 23, 42, 0.07)',
      shadowCard: '0 1px 4px rgba(15, 23, 42, 0.05)',
    },
  },
  {
    id: 'islands-dark',
    name: 'Islands Dark',
    subtitle: 'IntelliJ IDEA 新版默认暗色岛屿',
    isDark: true,
    palette: {
      canvasBg: '#2B2D30',
      islandBg: '#1E1F22',
      cardBg: '#232529',
      elevatedBg: '#2B2D30',
      inputBg: '#2B2D30',
      hoverBg: 'rgba(255, 255, 255, 0.06)',
      border: 'rgba(255, 255, 255, 0.09)',
      borderStrong: 'rgba(255, 255, 255, 0.16)',
      textPrimary: '#DFE1E5',
      textSecondary: '#A8ADBD',
      textMuted: '#6F737A',
      accent: '#3574F0',
      success: '#57965C',
      warning: '#D69E2E',
      error: '#E5534B',
      info: '#548AF7',
      terminalBg: '#18191C',
      terminalText: '#DFE1E5',
      terminalMuted: '#6F737A',
      terminalWarn: '#F2C55C',
      terminalError: '#F75464',
      scrollbarThumb: 'rgba(180, 188, 204, 0.24)',
      scrollbarThumbHover: 'rgba(180, 188, 204, 0.42)',
      shadowIsland: '0 2px 10px rgba(0, 0, 0, 0.22)',
      shadowCard: '0 1px 3px rgba(0, 0, 0, 0.16)',
    },
  },
  {
    id: 'islands-light',
    name: 'Islands Light',
    subtitle: 'IntelliJ IDEA 清爽日间岛屿',
    badge: '护眼亮色',
    isDark: false,
    palette: {
      canvasBg: '#EBECF0',
      islandBg: '#FFFFFF',
      cardBg: '#FFFFFF',
      elevatedBg: '#F7F8FA',
      inputBg: '#FFFFFF',
      hoverBg: 'rgba(15, 23, 42, 0.045)',
      border: 'rgba(15, 23, 42, 0.09)',
      borderStrong: 'rgba(15, 23, 42, 0.16)',
      textPrimary: '#1E2024',
      textSecondary: '#5A606B',
      textMuted: '#868C98',
      accent: '#3574F0',
      success: '#2E8540',
      warning: '#C97A16',
      error: '#DB3B4B',
      info: '#3574F0',
      terminalBg: '#F7F8FA',
      terminalText: '#1E2024',
      terminalMuted: '#7B818E',
      terminalWarn: '#B45309',
      terminalError: '#C81E1E',
      scrollbarThumb: 'rgba(30, 32, 36, 0.2)',
      scrollbarThumbHover: 'rgba(30, 32, 36, 0.36)',
      shadowIsland: '0 2px 10px rgba(15, 23, 42, 0.05)',
      shadowCard: '0 1px 2px rgba(15, 23, 42, 0.04)',
    },
  },
  {
    id: 'islands-darcula',
    name: 'Islands Darcula',
    subtitle: 'JetBrains 经典低对比 Darcula 岛屿',
    isDark: true,
    palette: {
      canvasBg: '#3C3F41',
      islandBg: '#2B2B2B',
      cardBg: '#313335',
      elevatedBg: '#3C3F41',
      inputBg: '#3C3F41',
      hoverBg: 'rgba(255, 255, 255, 0.06)',
      border: 'rgba(255, 255, 255, 0.1)',
      borderStrong: 'rgba(255, 255, 255, 0.18)',
      textPrimary: '#BBBBBB',
      textSecondary: '#9AA0A6',
      textMuted: '#787878',
      accent: '#4A88C7',
      success: '#629755',
      warning: '#BBB529',
      error: '#CF5B56',
      info: '#6897BB',
      terminalBg: '#232525',
      terminalText: '#CCCCCC',
      terminalMuted: '#7F8488',
      terminalWarn: '#E5C07B',
      terminalError: '#E06C75',
      scrollbarThumb: 'rgba(200, 200, 200, 0.22)',
      scrollbarThumbHover: 'rgba(200, 200, 200, 0.38)',
      shadowIsland: '0 2px 10px rgba(0, 0, 0, 0.24)',
      shadowCard: '0 1px 3px rgba(0, 0, 0, 0.18)',
    },
  },
  {
    id: 'tokyo-night',
    name: 'Tokyo Night',
    subtitle: '东京夜色蓝黑与霓虹电光蓝紫',
    badge: '极客热门',
    isDark: true,
    palette: {
      canvasBg: '#16161E',
      islandBg: '#1A1B26',
      cardBg: '#1F2335',
      elevatedBg: '#24283B',
      inputBg: '#1A1B26',
      hoverBg: 'rgba(122, 162, 247, 0.08)',
      border: 'rgba(122, 162, 247, 0.14)',
      borderStrong: 'rgba(122, 162, 247, 0.28)',
      textPrimary: '#C0CAF5',
      textSecondary: '#9AA5CE',
      textMuted: '#565F89',
      accent: '#7AA2F7',
      success: '#9ECE6A',
      warning: '#E0AF68',
      error: '#F7768E',
      info: '#7DCFFF',
      terminalBg: '#13141C',
      terminalText: '#C0CAF5',
      terminalMuted: '#565F89',
      terminalWarn: '#E0AF68',
      terminalError: '#F7768E',
      scrollbarThumb: 'rgba(122, 162, 247, 0.24)',
      scrollbarThumbHover: 'rgba(122, 162, 247, 0.44)',
      shadowIsland: '0 4px 16px rgba(10, 12, 24, 0.42)',
      shadowCard: '0 2px 6px rgba(10, 12, 24, 0.28)',
    },
  },
  {
    id: 'catppuccin-mocha',
    name: 'Catppuccin Mocha',
    subtitle: '柔和莫兰迪暖暗色 · 久看不累',
    badge: '社区爆款',
    isDark: true,
    palette: {
      canvasBg: '#181825',
      islandBg: '#1E1E2E',
      cardBg: '#242437',
      elevatedBg: '#313244',
      inputBg: '#181825',
      hoverBg: 'rgba(203, 166, 247, 0.08)',
      border: 'rgba(205, 214, 244, 0.1)',
      borderStrong: 'rgba(203, 166, 247, 0.25)',
      textPrimary: '#CDD6F4',
      textSecondary: '#A6ADC8',
      textMuted: '#6C7086',
      accent: '#CBA6F7',
      success: '#A6E3A1',
      warning: '#F9E2AF',
      error: '#F38BA8',
      info: '#89B4FA',
      terminalBg: '#11111B',
      terminalText: '#CDD6F4',
      terminalMuted: '#6C7086',
      terminalWarn: '#F9E2AF',
      terminalError: '#F38BA8',
      scrollbarThumb: 'rgba(205, 214, 244, 0.2)',
      scrollbarThumbHover: 'rgba(203, 166, 247, 0.4)',
      shadowIsland: '0 4px 14px rgba(10, 10, 18, 0.36)',
      shadowCard: '0 1px 4px rgba(10, 10, 18, 0.24)',
    },
  },
  {
    id: 'catppuccin-latte',
    name: 'Catppuccin Latte',
    subtitle: '温润奶油浅色 · 柔和不刺眼',
    isDark: false,
    palette: {
      canvasBg: '#E6E9EF',
      islandBg: '#EFF1F5',
      cardBg: '#FAFBFD',
      elevatedBg: '#E6E9EF',
      inputBg: '#FFFFFF',
      hoverBg: 'rgba(136, 57, 239, 0.06)',
      border: 'rgba(76, 79, 105, 0.11)',
      borderStrong: 'rgba(136, 57, 239, 0.24)',
      textPrimary: '#4C4F69',
      textSecondary: '#6C6F85',
      textMuted: '#8C8FA1',
      accent: '#8839EF',
      success: '#40A02B',
      warning: '#DF8E1D',
      error: '#D20F39',
      info: '#1E66F5',
      terminalBg: '#F4F6FA',
      terminalText: '#4C4F69',
      terminalMuted: '#8C8FA1',
      terminalWarn: '#B45309',
      terminalError: '#D20F39',
      scrollbarThumb: 'rgba(76, 79, 105, 0.2)',
      scrollbarThumbHover: 'rgba(136, 57, 239, 0.36)',
      shadowIsland: '0 2px 10px rgba(76, 79, 105, 0.07)',
      shadowCard: '0 1px 3px rgba(76, 79, 105, 0.05)',
    },
  },
  {
    id: 'nord',
    name: 'Nord 极地',
    subtitle: '北欧冷灰蓝 · 克制清透工作台',
    isDark: true,
    palette: {
      canvasBg: '#272C36',
      islandBg: '#2E3440',
      cardBg: '#353C4A',
      elevatedBg: '#3B4252',
      inputBg: '#2E3440',
      hoverBg: 'rgba(136, 192, 208, 0.08)',
      border: 'rgba(216, 222, 233, 0.1)',
      borderStrong: 'rgba(136, 192, 208, 0.25)',
      textPrimary: '#ECEFF4',
      textSecondary: '#D8DEE9',
      textMuted: '#81A1C1',
      accent: '#88C0D0',
      success: '#A3BE8C',
      warning: '#EBCB8B',
      error: '#BF616A',
      info: '#81A1C1',
      terminalBg: '#242933',
      terminalText: '#ECEFF4',
      terminalMuted: '#7B88A1',
      terminalWarn: '#EBCB8B',
      terminalError: '#BF616A',
      scrollbarThumb: 'rgba(216, 222, 233, 0.2)',
      scrollbarThumbHover: 'rgba(136, 192, 208, 0.42)',
      shadowIsland: '0 3px 12px rgba(15, 20, 28, 0.32)',
      shadowCard: '0 1px 3px rgba(15, 20, 28, 0.2)',
    },
  },
  {
    id: 'emerald-dark',
    name: 'Emerald Night',
    subtitle: '现代数据库暗黑翡翠绿极客风',
    isDark: true,
    palette: {
      canvasBg: '#0E1114',
      islandBg: '#14181D',
      cardBg: '#1A1F26',
      elevatedBg: '#222831',
      inputBg: '#14181D',
      hoverBg: 'rgba(16, 185, 129, 0.08)',
      border: 'rgba(255, 255, 255, 0.08)',
      borderStrong: 'rgba(16, 185, 129, 0.3)',
      textPrimary: '#EDEDED',
      textSecondary: '#A1A8B3',
      textMuted: '#6B7280',
      accent: '#10B981',
      success: '#22C55E',
      warning: '#F59E0B',
      error: '#EF4444',
      info: '#38BDF8',
      terminalBg: '#0B0D10',
      terminalText: '#E5E7EB',
      terminalMuted: '#6B7280',
      terminalWarn: '#FBBF24',
      terminalError: '#F87171',
      scrollbarThumb: 'rgba(161, 168, 179, 0.22)',
      scrollbarThumbHover: 'rgba(16, 185, 129, 0.42)',
      shadowIsland: '0 4px 16px rgba(0, 0, 0, 0.4)',
      shadowCard: '0 1px 4px rgba(0, 0, 0, 0.28)',
    },
  },
]

const PRESET_MAP = new Map<string, ThemePreset>(THEME_PRESETS.map((p) => [p.id, p]))

export function normalizeThemeSetting(raw?: string): ThemeSettingValue {
  if (!raw || raw === 'dark') return 'fluent-dark'
  if (raw === 'light') return 'fluent-light'
  if (raw === 'auto') return 'auto'
  const found = PRESET_MAP.get(raw)
  if (found) return found.id
  return 'fluent-dark'
}

export function resolveThemePreset(rawTheme: string | undefined, systemPrefersDark: boolean): ThemePreset {
  const normalized = normalizeThemeSetting(rawTheme)
  if (normalized === 'auto') {
    return PRESET_MAP.get(systemPrefersDark ? 'fluent-dark' : 'fluent-light') ?? THEME_PRESETS[0]
  }
  return PRESET_MAP.get(normalized) ?? THEME_PRESETS[0]
}

function parseHex(hex: string): [number, number, number] {
  const clean = hex.replace('#', '')
  if (clean.length !== 6) return [53, 116, 240]
  return [
    parseInt(clean.slice(0, 2), 16),
    parseInt(clean.slice(2, 4), 16),
    parseInt(clean.slice(4, 6), 16),
  ]
}

function hexAlpha(hex: string, alpha: number): string {
  const [r, g, b] = parseHex(hex)
  return `rgba(${r}, ${g}, ${b}, ${alpha})`
}

function adjustHex(hex: string, delta: number): string {
  const [r, g, b] = parseHex(hex)
  const clamp = (v: number) => Math.max(0, Math.min(255, Math.round(v)))
  const toHex = (v: number) => clamp(v).toString(16).padStart(2, '0')
  return `#${toHex(r + delta)}${toHex(g + delta)}${toHex(b + delta)}`
}

function contrastTextOn(hex: string): string {
  const [r, g, b] = parseHex(hex)
  const luminance = (0.299 * r + 0.587 * g + 0.114 * b) / 255
  return luminance > 0.64 ? '#15181E' : '#FFFFFF'
}

function sanitizeAccent(raw?: string): string {
  if (!raw) return ''
  const s = raw.trim()
  return /^#[0-9a-fA-F]{6}$/.test(s) ? s.toUpperCase() : ''
}

export function resolveRadiusValues(mode?: string): {
  islandRadius: string
  cardRadius: string
  controlRadius: string
} {
  switch (mode) {
    case 'sharp':
      return { islandRadius: '8px', cardRadius: '6px', controlRadius: '4px' }
    case 'soft':
      return { islandRadius: '16px', cardRadius: '14px', controlRadius: '10px' }
    default:
      return { islandRadius: '12px', cardRadius: '10px', controlRadius: '7px' }
  }
}

export function resolveDensityValues(mode?: string): {
  shellGap: string
  contentPad: string
  headerHeight: string
  heightSmall: string
  heightMedium: string
} {
  if (mode === 'compact') {
    return {
      shellGap: '8px',
      contentPad: '14px',
      headerHeight: '48px',
      heightSmall: '26px',
      heightMedium: '30px',
    }
  }
  return {
    shellGap: '10px',
    contentPad: '18px',
    headerHeight: '54px',
    heightSmall: '28px',
    heightMedium: '34px',
  }
}

export function buildThemeBundle(
  preset: ThemePreset,
  options: ThemeStyleOptions = {}
): {
  cssVars: Record<string, string>
  naiveOverrides: GlobalThemeOverrides
  effectiveAccent: string
} {
  const p = preset.palette
  const effectiveAccent = sanitizeAccent(options.accent) || p.accent
  const accentHover = adjustHex(effectiveAccent, preset.isDark ? 18 : -16)
  const accentPressed = adjustHex(effectiveAccent, preset.isDark ? -18 : -32)
  const accentSoft = hexAlpha(effectiveAccent, preset.isDark ? 0.18 : 0.12)
  const accentSoftHover = hexAlpha(effectiveAccent, preset.isDark ? 0.25 : 0.18)
  const textOnAccent = contrastTextOn(effectiveAccent)

  const radius = resolveRadiusValues(options.radius)
  const density = resolveDensityValues(options.density)

  const cssVars: Record<string, string> = {
    '--dm-canvas-bg': p.canvasBg,
    '--dm-island-bg': p.islandBg,
    '--dm-card-bg': p.cardBg,
    '--dm-elevated-bg': p.elevatedBg,
    '--dm-input-bg': p.inputBg,
    '--dm-hover-bg': p.hoverBg,
    '--dm-border': p.border,
    '--dm-border-strong': p.borderStrong,
    '--dm-text-primary': p.textPrimary,
    '--dm-text-secondary': p.textSecondary,
    '--dm-text-muted': p.textMuted,
    '--dm-accent': effectiveAccent,
    '--dm-accent-hover': accentHover,
    '--dm-accent-pressed': accentPressed,
    '--dm-accent-soft': accentSoft,
    '--dm-accent-text': textOnAccent,
    '--dm-success': p.success,
    '--dm-warning': p.warning,
    '--dm-error': p.error,
    '--dm-info': p.info,
    '--dm-terminal-bg': p.terminalBg,
    '--dm-terminal-text': p.terminalText,
    '--dm-terminal-muted': p.terminalMuted,
    '--dm-terminal-warn': p.terminalWarn,
    '--dm-terminal-error': p.terminalError,
    '--dm-scrollbar-thumb': p.scrollbarThumb,
    '--dm-scrollbar-thumb-hover': p.scrollbarThumbHover,
    '--dm-radius-island': radius.islandRadius,
    '--dm-radius-card': radius.cardRadius,
    '--dm-radius-control': radius.controlRadius,
    '--dm-shell-gap': density.shellGap,
    '--dm-content-pad': density.contentPad,
    '--dm-header-height': density.headerHeight,
    '--dm-shadow-island': p.shadowIsland,
    '--dm-shadow-card': p.shadowCard,
  }

  const naiveOverrides: GlobalThemeOverrides = {
    common: {
      fontFamily:
        "'Inter', 'Microsoft YaHei UI', 'PingFang SC', system-ui, -apple-system, sans-serif",
      fontFamilyMono:
        "'JetBrains Mono', 'Cascadia Mono', 'Consolas', monospace",
      primaryColor: effectiveAccent,
      primaryColorHover: accentHover,
      primaryColorPressed: accentPressed,
      primaryColorSuppl: effectiveAccent,
      infoColor: p.info,
      infoColorHover: adjustHex(p.info, preset.isDark ? 16 : -14),
      infoColorPressed: adjustHex(p.info, -20),
      successColor: p.success,
      successColorHover: adjustHex(p.success, preset.isDark ? 16 : -14),
      successColorPressed: adjustHex(p.success, -20),
      warningColor: p.warning,
      warningColorHover: adjustHex(p.warning, preset.isDark ? 16 : -14),
      warningColorPressed: adjustHex(p.warning, -20),
      errorColor: p.error,
      errorColorHover: adjustHex(p.error, preset.isDark ? 16 : -14),
      errorColorPressed: adjustHex(p.error, -20),
      bodyColor: p.canvasBg,
      cardColor: p.cardBg,
      modalColor: p.islandBg,
      popoverColor: p.elevatedBg,
      tableColor: p.cardBg,
      inputColor: p.inputBg,
      codeColor: p.elevatedBg,
      tagColor: p.elevatedBg,
      borderColor: p.border,
      dividerColor: p.border,
      textColorBase: p.textPrimary,
      textColor1: p.textPrimary,
      textColor2: p.textSecondary,
      textColor3: p.textMuted,
      borderRadius: radius.controlRadius,
      borderRadiusSmall: radius.controlRadius,
      heightSmall: density.heightSmall,
      heightMedium: density.heightMedium,
    },
    Layout: {
      color: 'transparent',
      siderColor: p.islandBg,
      headerColor: p.islandBg,
      siderBorderColor: p.border,
      headerBorderColor: p.border,
    },
    Card: {
      color: p.cardBg,
      colorEmbedded: p.elevatedBg,
      borderColor: p.border,
      borderRadius: radius.cardRadius,
      titleTextColor: p.textPrimary,
    },
    Menu: {
      borderRadius: radius.controlRadius,
      itemColorActive: accentSoft,
      itemColorActiveHover: accentSoftHover,
      itemColorHover: p.hoverBg,
      itemTextColor: p.textSecondary,
      itemTextColorHover: p.textPrimary,
      itemTextColorActive: effectiveAccent,
      itemTextColorActiveHover: effectiveAccent,
      itemIconColor: p.textMuted,
      itemIconColorHover: p.textPrimary,
      itemIconColorActive: effectiveAccent,
      itemIconColorActiveHover: effectiveAccent,
    },
    Button: {
      borderRadiusTiny: radius.controlRadius,
      borderRadiusSmall: radius.controlRadius,
      borderRadiusMedium: radius.controlRadius,
      borderRadiusLarge: radius.cardRadius,
      textColorPrimary: textOnAccent,
      textColorHoverPrimary: textOnAccent,
      textColorPressedPrimary: textOnAccent,
      textColorFocusPrimary: textOnAccent,
    },
    Radio: {
      buttonBorderRadius: radius.controlRadius,
      buttonColorActive: effectiveAccent,
      buttonTextColorActive: textOnAccent,
      buttonBorderColor: p.border,
      buttonBorderColorActive: effectiveAccent,
    },
    Input: {
      color: p.inputBg,
      colorFocus: p.inputBg,
      border: `1px solid ${p.border}`,
      borderHover: `1px solid ${p.borderStrong}`,
      borderFocus: `1px solid ${effectiveAccent}`,
    },
    Select: {
      peers: {
        InternalSelection: {
          color: p.inputBg,
          border: `1px solid ${p.border}`,
          borderHover: `1px solid ${p.borderStrong}`,
          borderActive: `1px solid ${effectiveAccent}`,
        },
      },
    },
    Modal: {
      color: p.islandBg,
      borderRadius: radius.islandRadius,
    },
    Drawer: {
      color: p.islandBg,
    },
    Popover: {
      color: p.elevatedBg,
      borderRadius: radius.cardRadius,
    },
    Tooltip: {
      color: p.elevatedBg,
      textColor: p.textPrimary,
      borderRadius: radius.controlRadius,
    },
    Tag: {
      borderRadius: radius.controlRadius,
    },
    Descriptions: {
      thColor: p.elevatedBg,
      tdColor: p.cardBg,
      borderColor: p.border,
    },
  }

  return { cssVars, naiveOverrides, effectiveAccent }
}
