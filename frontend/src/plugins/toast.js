import Toast from '../components/Toast'

const statusText = code => {
  if (code >= 500) return 'Server error'
  if (code == 401 /* unauthorized */) return 'Unauthorized'
  if (code == 403 /* forbidden */) return 'Forbidden'
  if (code == 404 /* not found */) return 'Resource not found'
  if (code == 409 /* conflict */) return 'Resource conflict'
  if (code == 413 /* payload too large */) return 'Too large file'
  if (code == 429 /* too many requests */) return 'Too many requests'
  return 'Invalid data'
}

export default {
  install(Vue, options) {
    const openToast = (parent, text, color) => {
      const div = document.createElement('div')
      document.body.appendChild(div)

      const Component = Vue.extend(Toast)
      const vm = new Component({parent, propsData: {text, color}})
      vm.$mount(div)

      vm.$on('close', () => {
        vm.$destroy()
        document.body.removeChild(vm.$el)
      })
    }

    Vue.prototype.$toast = function(text) {
      openToast(this, text, '#000000')
    }
    Vue.prototype.$toastSuccess = function(text) {
      openToast(this, text, '#24c24c')
    }
    Vue.prototype.$toastInfo = function(text) {
      openToast(this, text, '#4e98e7')
    }
    Vue.prototype.$toastWarn = function(text) {
      openToast(this, text, '#ff9151')
    }
    Vue.prototype.$toastError = function(text) {
      openToast(this, text, '#ff5151')
    }
    Vue.prototype.$toastHTTPError = function({response}) {
      const text = response ? statusText(response.status) : 'Сервер недоступен'
      openToast(this, text, '#ff5151')
    }
  }
}
