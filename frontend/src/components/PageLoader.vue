<template lang="pug">
  #page-loader(:class="{ loading }")
    .loader-wave(v-if="loading")
    slot
</template>

<script>
  export default {
    name: 'page-loader',
    props: {
      loading: {type: Boolean, required: true}
    }
  }
</script>

<style lang="scss">
  @import '../style/vars.scss';

  #page-loader {
    position: relative;

    &.loading > * {
      opacity: 0.4;
      pointer-events: none;
      user-select: none;
    }

    > .loader-wave {
      background: url(~@/wave.svg) repeat-x;
      position: fixed;
      bottom: 0;
      width: 6400px;
      height: 198px;
      animation: page-loader-wave $loader-anim-time cubic-bezier(0.36, 0.45, 0.63, 0.53) infinite;
      opacity: 1;
      z-index: 1000;
    }
  }

  @keyframes page-loader-wave {
    0% {
      left: 0;
    }
    100% {
      left: -1600px;
    }
  }
</style>
