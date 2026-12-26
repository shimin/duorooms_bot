<template lang="pug">
  page-loader(:loading="loading")
    page-menu(:loading="loading")
      router-view(@loading="setLoading")
</template>

<script>
  import PageMenu from './PageMenu'
  import PageLoader from '../components/PageLoader'

  export default {
    name: 'app',
    components: {
      PageMenu,
      PageLoader
    },
    data() {
      return {loading: false}
    },
    methods: {
      setLoading(value) {
        this.loading = value
      }
    }
  }
</script>
