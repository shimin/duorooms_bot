export default {
  data() {
    return {loading: false}
  },
  methods: {
    setLoading(value) {
      this.loading = value
      this.$emit('loading', value)
    },
    $loading(promise, preventDone) {
      this.setLoading(true)
      return new Promise((resolve, reject) =>
        promise
          .then(e => {
            if (!preventDone) this.setLoading(false)
            resolve(e)
          })
          .catch(e => {
            this.setLoading(false)
            reject(e)
          })
      )
    }
  }
}
