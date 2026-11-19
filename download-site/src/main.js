import { createApp } from 'vue'
import App from './App.vue'
import faviconUrl from './assets/logo.png'
import './styles.css'

const iconLink = document.createElement('link')
iconLink.rel = 'icon'
iconLink.href = faviconUrl
document.head.appendChild(iconLink)

createApp(App).mount('#app')
