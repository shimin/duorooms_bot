<template lang="pug">
  .toast(@click="onClose" :style="{'background-color': color}") {{text}}
</template>

<script>
  export default {
    name: 'toast',
    props: {
      text: {type: String, required: true},
      color: {type: String, required: true}
    },
    data() {
      return {timeout: null}
    },
    created() {
      this.timeout = setTimeout(this.onClose, 4000)
    },
    methods: {
      onClose() {
        clearTimeout(this.timeout)
        this.$emit('close')
      }
    }
  }
</script>

<style lang="scss">
  .toast {
    position: fixed;
    bottom: 40px;
    max-width: 90%;
    width: 400px;
    left: calc(50% - 200px);
    z-index: 99999;
    font-size: 16px;
    line-height: 1em;
    color: #ffffff;
    padding: 10px;
    border-radius: 5px;
    text-align: center;
    user-select: none;
    cursor: pointer;
    animation: toast-anim 3.3s ease-in-out forwards;

    @media (max-width: 900px) {
      width: 90%;
      left: 5%;
    }
  }

  @keyframes toast-anim {
    0% {
      transform: scaleX(0) translateY(100%);
    }
    5% {
      transform: scaleX(1) translateY(0);
    }
    92% {
      opacity: 1;
    }
    100% {
      opacity: 0;
    }
  }
</style>
