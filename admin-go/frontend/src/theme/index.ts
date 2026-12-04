import type { ThemeConfig } from 'antd'
import { theme as antdTheme } from 'antd'

export const designTokens = {
  colors: {
    primary: '#2563eb', primaryHover: '#1d4ed8', primaryLight: '#eff6ff', secondary: '#111827',
    success: '#16a34a', successLight: '#f0fdf4', warning: '#d97706', warningLight: '#fffbeb',
    error: '#dc2626', errorLight: '#fef2f2', info: '#2563eb', infoLight: '#eff6ff',
    purple: '#7c3aed', purpleLight: '#f5f3ff', neutral: '#6b7280', neutralLight: '#f3f4f6',
  },
  gradients: { primary: '#2563eb', success: '#16a34a', warning: '#d97706', error: '#dc2626', purple: '#7c3aed', blue: '#2563eb', brass: '#d97706' },
  surfaces: { base: '#f7f8fa', frame: '#f9fafb', panel: '#ffffff', panelMuted: '#f9fafb', panelHover: '#f3f4f6', border: '#e5e7eb', borderSubtle: '#eef0f3' },
  text: { primary: '#111827', secondary: '#6b7280', tertiary: '#9ca3af', quaternary: '#9ca3af' },
  radii: { sm: '6px', base: '6px', lg: '10px', xl: '10px', pill: '999px' },
  shadows: { sm: 'none', md: '0 4px 16px rgba(0, 0, 0, 0.08)', lg: '0 4px 16px rgba(0, 0, 0, 0.08)', xl: '0 4px 16px rgba(0, 0, 0, 0.08)', glow: { primary: 'none', success: 'none', warning: 'none', error: 'none' } },
  transitions: { fast: '150ms ease', base: '150ms ease', slow: '200ms ease' },
}

export const darkTheme: ThemeConfig = {
  algorithm: antdTheme.defaultAlgorithm,
  token: {
    colorPrimary: '#2563eb', colorInfo: '#2563eb', colorSuccess: '#16a34a', colorWarning: '#d97706', colorError: '#dc2626',
    colorBgBase: '#f7f8fa', colorBgLayout: '#f7f8fa', colorBgContainer: '#ffffff', colorBgElevated: '#ffffff', colorBgSpotlight: '#111827',
    colorText: '#111827', colorTextSecondary: '#6b7280', colorTextTertiary: '#9ca3af', colorTextQuaternary: '#9ca3af',
    colorBorder: '#e5e7eb', colorBorderSecondary: '#eef0f3', colorFill: '#f9fafb', colorFillSecondary: '#f3f4f6', colorFillTertiary: '#f9fafb', colorFillQuaternary: '#f9fafb',
    borderRadius: 6, borderRadiusLG: 10, borderRadiusSM: 6, borderRadiusXS: 4,
    fontFamily: 'Inter, "PingFang SC", "Microsoft YaHei", system-ui, sans-serif', fontSize: 14, fontSizeLG: 16, fontSizeSM: 12, fontSizeXL: 20, lineHeight: 1.5,
    controlHeight: 36, controlHeightLG: 40, controlHeightSM: 32, padding: 16, paddingLG: 24, paddingSM: 12, paddingXS: 8, paddingXXS: 4, margin: 16, marginLG: 24, marginSM: 12, marginXS: 8, marginXXS: 4,
    boxShadow: '0 4px 16px rgba(0, 0, 0, 0.08)', boxShadowSecondary: '0 4px 16px rgba(0, 0, 0, 0.08)', motionDurationFast: '150ms', motionDurationMid: '150ms', motionDurationSlow: '200ms',
  },
  components: {
    Layout: { headerBg: '#ffffff', siderBg: '#ffffff', bodyBg: '#f7f8fa', headerHeight: 56, headerPadding: '0 24px' },
    Menu: { itemBg: 'transparent', subMenuItemBg: 'transparent', itemColor: '#6b7280', itemSelectedBg: '#eff6ff', itemSelectedColor: '#2563eb', itemHoverBg: '#f9fafb', itemHoverColor: '#111827', itemBorderRadius: 6, itemMarginInline: 0, itemHeight: 36, iconSize: 16, groupTitleColor: '#9ca3af' },
    Card: { headerBg: '#ffffff', colorBgContainer: '#ffffff', borderRadiusLG: 10, paddingLG: 16 },
    Table: { headerBg: '#f9fafb', headerColor: '#6b7280', rowHoverBg: '#f9fafb', borderColor: '#e5e7eb', cellPaddingBlock: 12, cellPaddingInline: 16, headerBorderRadius: 0 },
    Button: { borderRadius: 6, borderRadiusLG: 6, borderRadiusSM: 6, controlHeight: 36, controlHeightLG: 40, controlHeightSM: 32, paddingInline: 14, paddingInlineLG: 16, paddingInlineSM: 10, fontWeight: 500, primaryShadow: 'none', defaultBorderColor: '#e5e7eb', defaultBg: '#ffffff' },
    Input: { borderRadius: 6, borderRadiusLG: 6, borderRadiusSM: 6, controlHeight: 36, controlHeightLG: 40, controlHeightSM: 32, paddingInline: 10, colorBgContainer: '#ffffff', hoverBorderColor: '#93c5fd', activeBorderColor: '#2563eb', activeShadow: '0 0 0 2px rgba(37,99,235,.2)' },
    Select: { borderRadius: 6, controlHeight: 36, controlHeightLG: 40, controlHeightSM: 32, optionSelectedBg: '#eff6ff', optionActiveBg: '#f9fafb', colorBgContainer: '#ffffff' },
    Modal: { borderRadiusLG: 10, headerBg: '#ffffff', contentBg: '#ffffff', footerBg: '#ffffff' }, Drawer: { colorBgElevated: '#ffffff' },
    Dropdown: { borderRadiusLG: 6, paddingBlock: 4, colorBgElevated: '#ffffff', controlItemBgHover: '#f9fafb', controlItemBgActive: '#eff6ff' },
    Tag: { borderRadiusSM: 4, defaultBg: '#f3f4f6' }, Tabs: { itemSelectedColor: '#2563eb', itemHoverColor: '#2563eb', itemColor: '#6b7280', inkBarColor: '#2563eb' }, Statistic: { titleFontSize: 13, contentFontSize: 28 }, Progress: { defaultColor: '#2563eb', remainingColor: '#e5e7eb' }, Tooltip: { colorBgSpotlight: '#111827', borderRadius: 6 }, Pagination: { itemBg: '#ffffff', itemActiveBg: '#eff6ff', borderRadius: 6, colorBgTextHover: '#f3f4f6' },
  },
}

export default darkTheme
