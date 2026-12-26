<template lang="pug">
  .tabs-field
    div(v-for="tab in tabs" :key="tab"
        :class="{ selected: tab == value }"
        @click="onSelect(tab)")
      span {{ tab.toUpperCase() }}
</template>

<script>
  export default {
    name: 'tabs-field',
    props: {
      value: {type: String, required: true},
      tabs: {type: Array, default: () => ['ru', 'en', 'am']}
    },
    data() {
      return {}
    },
    methods: {
      onSelect(tab) {
        this.$emit('input', tab)
      }
    }
  }
</script>

<style lang="scss">
  @import '../../style/vars.scss';

  .tabs-field {
    position: relative;
    display: flex;
    flex-direction: row;
    margin-bottom: 10px;
    background-color: $fore-color;
    border-radius: 3px;
    font-size: 17px;
    border: 1px solid $border-color;

    div {
      padding: 8px 40px;
      color: $main-color;
      text-align: center;
      user-select: none;
      cursor: pointer;
      &:hover {
        background-color: $fore-color-hover;
      }
      &:active {
        background-color: $fore-color-active;
      }
      &.selected {
        color: $fore-color;
        background-color: $success-color;
      }
    }

    @media (max-width: 900px) {
      width: 100%;
      div {
        flex-grow: 1;
      }
    }
  }
</style>
