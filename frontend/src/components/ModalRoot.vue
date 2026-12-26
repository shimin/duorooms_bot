<template lang="pug">
  transition(name="modal-fade-scale")
    .modal-root(v-if="show" @mousedown.self="onMask")
      component(:is="formComponent" v-bind="formProps" v-on="$listeners"
                @success="onSuccess" @close="onClose" @loading="onLoading")
</template>

<script>
  export default {
    name: 'modal-root',
    props: ['formComponent', 'formProps'],
    data() {
      return {show: false}
    },
    created() {
      if (this.formProps.escPrevent) return
      window.addEventListener('keydown', this.onKeyDown)
    },
    destroyed() {
      window.removeEventListener('keydown', this.onKeyDown)
    },
    methods: {
      onKeyDown(e) {
        const escapeKey = e.keyCode == 27 || e.key == 'Escape' || e.key == 'Esc'
        if (escapeKey) this.$emit('close')
      },
      onSuccess(e) {
        this.$emit('success', e)
      },
      onClose(e) {
        this.$emit('close', e)
      },
      onLoading(value) {
        this.$emit('loading', value)
      },
      onMask() {
        if (!this.formProps.maskPrevent) this.onClose()
      }
    }
  }
</script>

<style lang="scss">
  @import '../style/vars.scss';

  .modal-root {
    position: fixed;
    left: 0;
    top: 0;
    width: 100%;
    height: 100%;
    background-color: rgba(0, 0, 0, 0.8);
    display: flex;
    justify-content: center;
    align-items: center;
    z-index: 500;

    .modal-form {
      background-color: $fore-color;
      width: 500px;
      max-width: calc(100% - 10px);
      border-radius: 3px;

      > .header {
        height: 50px;
        border-bottom: 1px solid $border-color;
        display: flex;
        align-items: center;
        justify-content: center;
        text-align: center;
        font-size: 18px;
        padding: 5px;
      }

      .body {
        max-height: calc(100vh - 130px);
        overflow: auto;
        padding: 20px;
      }

      .footer {
        padding: 10px;
        height: 60px;
        display: flex;
        align-items: center;
        justify-content: center;

        .btn {
          position: relative;
          height: 40px;
          min-width: 120px;
          display: inline-flex;
          align-items: center;
          justify-content: center;
          cursor: pointer;
          user-select: none;
          padding: 0 15px;
          margin: 0 2px;
          font-size: 16px;
          border-radius: 3px;
          color: $fore-color;
          &.success {
            background-color: $success-color;
          }
          &.accent {
            background-color: $accent-color;
          }
          &::after {
            content: '';
            position: absolute;
            left: 0;
            top: 0;
            width: 100%;
            height: 100%;
          }
          &:hover::after {
            background-color: $fore-color;
            opacity: 0.4;
          }
          &:active::after {
            background-color: $main-color;
            opacity: 0.1;
          }
        }
      }
    }
  }

  @media (max-width: 900px) {
    .modal-root {
      .modal-form {
        .body {
          padding: 10px;
        }
      }
    }
  }

  .modal-fade-scale-enter-active,
  .modal-fade-scale-leave-active,
  .modal-fade-scale-enter-active > *,
  .modal-fade-scale-leave-active > * {
    transition: all 0.2s;
  }

  .modal-fade-scale-enter,
  .modal-fade-scale-leave-to {
    opacity: 0;
  }
  .modal-fade-scale-enter > * {
    transform: scale(1.2);
  }
</style>
