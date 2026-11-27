import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import router from './router'
import './style.css'
import { initAccessibleValidationSync } from './utils/modernWeb'
import { initLocaleSync } from './i18n'

initLocaleSync()
const app = createApp(App)
app.use(createPinia())
app.use(router)
app.mount('#app')

initAccessibleValidationSync()
