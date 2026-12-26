<template lang="pug">
  text-field.password-field(:value="value" :type="type" bold
                            v-bind="$attrs" v-on="$listeners")
    i.fa(:class="iconClass" @click="show = !show")
</template>

<script>
  import TextField from './Text'

  export default {
    name: 'password-field',
    props: {
      value: {type: String, required: true}
    },
    components: {TextField},
    data() {
      return {show: false}
    },
    computed: {
      type() {
        return this.show ? 'text' : 'password'
      },
      iconClass() {
        return {
          hide: !this.value,
          'fa-eye': this.show,
          'fa-eye-slash': !this.show
        }
      }
    }
  }
</script>

<style lang="scss">
  @import '../../style/vars.scss';

  .password-field {
    i {
      position: absolute;
      right: 6px;
      top: 25px;
      font-size: 22px;
      cursor: pointer;
      color: $main-color;
      transition: opacity 0.15s linear;
      opacity: 1;
      &.hide {
        opacity: 0;
      }
    }
  }
</style>
