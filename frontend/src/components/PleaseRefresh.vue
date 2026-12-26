<template lang="pug">
  .please-refresh
    .info
      i.fa.fa-exclamation-triangle
      .text
        span Loading error
        span Please, refresh a page
    .refresh(@click="onRefresh")
      i.fa.fa-refresh
      span Refresh
</template>

<script>
  export default {
    name: 'please-refresh',
    methods: {
      onRefresh() {
        window.location.reload()
      }
    }
  }
</script>

<style lang="scss">
  @import '../style/vars.scss';

  .please-refresh {
    display: inline-flex;
    flex-direction: column;
    align-items: flex-end;

    &.margin {
      margin-top: 30px;
    }

    .info {
      display: flex;
      align-items: center;
      i {
        font-size: 45px;
        margin-right: 20px;
        color: $accent-color;
      }
      .text {
        display: flex;
        flex-direction: column;
        span {
          font-size: 16px;
          line-height: 1.5em;
        }
      }
    }

    .refresh {
      display: flex;
      align-items: center;
      margin-top: 20px;
      cursor: pointer;
      color: $action-color;
      &:hover {
        color: $action-color-hover;
      }

      i {
        font-size: 26px;
        margin-right: 10px;
      }
      span {
        font-size: 20px;
      }
    }
  }
</style>
