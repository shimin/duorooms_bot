import ModalRoot from '../components/ModalRoot'

export default {
  install(Vue, options) {
    const ModalClass = Vue.extend(ModalRoot)

    const openModal = (parent, formComponent, formProps) =>
      new Promise((resolve, reject) => {
        const propsData = {formComponent, formProps}

        const loaderElem = document.getElementById('page-loader')

        const modalElem = document.createElement('div')
        loaderElem.appendChild(modalElem)

        const vm = new ModalClass({parent, propsData})
        vm.$mount(modalElem)
        vm.show = true

        const closeModal = () => {
          vm.show = false
          setTimeout(() => {
            vm.$destroy()
            loaderElem.removeChild(vm.$el)
          }, 1000)
        }

        vm.$on('success', e => {
          closeModal()
          resolve(e)
        })
        vm.$on('close', e => {
          closeModal()
          reject(e)
        })
        vm.$on('loading', value => {
          parent.$emit('loading', value)
        })
      })

    Vue.prototype.$modal = function(component, props) {
      return openModal(this, component, props || {})
    }
  }
}
