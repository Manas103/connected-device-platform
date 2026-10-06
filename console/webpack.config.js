const path = require("path");
const HtmlWebpackPlugin = require("html-webpack-plugin");

module.exports = (env, argv) => ({
  mode: argv.mode || "development",
  entry: "./src/index.jsx",
  output: {
    path: path.resolve(__dirname, "dist"),
    filename: "bundle.[contenthash].js",
    clean: true,
  },
  resolve: {
    extensions: [".js", ".jsx"],
  },
  module: {
    rules: [
      {
        test: /\.jsx?$/,
        exclude: /node_modules/,
        use: "babel-loader",
      },
      {
        test: /\.css$/,
        use: ["style-loader", "css-loader"],
      },
    ],
  },
  plugins: [
    new HtmlWebpackPlugin({
      template: "./public/index.html",
    }),
  ],
  devServer: {
    port: 5173,
    proxy: [
      {
        context: ["/oauth", "/console", "/devices", "/applications"],
        target: process.env.API_ORIGIN || "http://localhost:3000",
      },
      {
        context: ["/webhooks"],
        target: process.env.WEBHOOK_API_ORIGIN || "http://localhost:4100",
      },
    ],
  },
});
