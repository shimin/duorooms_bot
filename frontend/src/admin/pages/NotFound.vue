<template lang="pug">
  .not-found-page
    .info
      span Page
      span.path {{$route.path}}
      span not found
    router-link(to="/") Return to main page
</template>

<style lang="scss">
  @import '../../style/vars.scss';

  .not-found-page {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;

    .info {
      display: flex;
      align-items: center;
      font-size: 20px;
      span {
        margin: 5px;
      }
      .path {
        border-bottom: 2px solid $dark-color;
      }
    }

    a {
      margin-top: 40px;
      font-size: 20px;
      color: $action-color;
      &:hover {
        color: $action-color-hover;
      }
    }

    @media (max-width: 900px) {
      .info {
        flex-direction: column;
      }
    }
  }
</style>
