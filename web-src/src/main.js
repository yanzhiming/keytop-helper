import { createApp } from 'vue'
import naive, { lightTheme } from 'naive-ui'
import App from './App.vue'
import './styles.css'

// Share the framework palette with custom controls and teleported drawers.
for (const key of ['primaryColor', 'primaryColorHover', 'primaryColorPressed', 'infoColor', 'successColor', 'warningColor', 'errorColor', 'textColor1', 'textColor2', 'textColor3', 'borderColor', 'dividerColor', 'bodyColor', 'cardColor', 'hoverColor', 'baseColor']) {
  document.documentElement.style.setProperty('--ui-' + key, lightTheme.common[key])
}

createApp(App).use(naive).mount('#app')
