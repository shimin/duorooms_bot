<template lang="pug">
  .bool-field
    .label(v-if="label")
      span {{label}}
    .flag(@click="onFlag")
      div(v-if="value")
</template>

<script>
  export default {
    name: 'bool-field',
    props: {
      value: {type: Boolean, required: true},
      label: {type: String, default: ''}
    },
    methods: {
      onFlag() {
        this.$emit('input', !this.value)
      }
    }
  }
</script>

<style lang="scss">
  @import '../../style/vars.scss';

  .bool-field {
    position: relative;
    display: flex;
    align-items: center;
    flex-direction: row;
    width: 100%;
    height: 50px;
    margin-bottom: 10px;
    background-color: $fore-color;
    border-radius: 3px;
    border: 1px solid $border-color;

    .label {
      padding: 0 8px;
      transition: all 0.2s linear;
      display: flex;
      align-items: center;
      justify-content: flex-start;
      font-size: 17px;
      font-weight: 400;
      line-height: 1em;
      color: $main-color;
      pointer-events: none;
    }

    .flag {
      position: relative;
      display: flex;
      align-items: center;
      justify-content: center;
      width: 30px;
      height: 30px;
      border: 1px solid $dark-color;
      border-radius: 3px;
      cursor: pointer;

      div {
        width: 20px;
        height: 20px;
        border-radius: 3px;
        background-color: $dark-color;
      }
    }
  }
</style>
