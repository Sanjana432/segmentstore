export default {
  "controls": [
    {
      "name": "case",
      "label": "Shutdown scenario",
      "value": "torn",
      "options": [
        [
          "torn",
          "Interrupted last record"
        ],
        [
          "normal",
          "Clean shutdown"
        ],
        [
          "damaged",
          "Complete record damaged"
        ]
      ]
    },
    {
      "name": "meter",
      "label": "Meter",
      "value": 1,
      "options": [
        [
          1,
          "Meter 1"
        ],
        [
          2,
          "Meter 2"
        ]
      ]
    }
  ],
  "view": "side",
  "chart": "bars",
  "download": "segment-recovery"
};
