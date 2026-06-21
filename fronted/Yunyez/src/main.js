import { createApp } from 'vue'
import './style.css'
import './styles/theme.scss'
import App from './App.vue'
import '../font_5088216_3b5m3hlg6kf/iconfont.css'
import '../font_color/iconfont.css'
import '../font_color/iconfont.js'
import router from './router'
// 1. 导入Pinia
import { createPinia } from 'pinia'
import { useLoginStore } from './store/login.js'


// 2. 创建Pinia实例
const pinia = createPinia()
const app = createApp(App)
app.use(pinia)
const loginStore = useLoginStore()
loginStore.loadLocalCacheAction()
app.use(router)

app.mount('#app')
