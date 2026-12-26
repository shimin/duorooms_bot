import 'style/vendor.js'
import 'style/index.scss'

import Vue from 'vue'
import App from './App.vue'

import VueDragscroll from 'vue-dragscroll'
Vue.use(VueDragscroll)

import ToastPlugin from 'plugins/toast'
Vue.use(ToastPlugin)

import ModalPlugin from 'plugins/modal'
Vue.use(ModalPlugin)

import Router from 'vue-router'
import routes from './routes'
Vue.use(Router)

new Vue({
  el: '#app',
  router: new Router(routes),
  render: h => h(App)
})
